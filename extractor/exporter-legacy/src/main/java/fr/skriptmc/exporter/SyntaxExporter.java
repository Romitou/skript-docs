package fr.skriptmc.exporter;

import ch.njol.skript.Skript;
import ch.njol.skript.classes.ClassInfo;
import ch.njol.skript.doc.Description;
import ch.njol.skript.doc.Documentation;
import ch.njol.skript.doc.DocumentationId;
import ch.njol.skript.doc.Examples;
import ch.njol.skript.doc.Name;
import ch.njol.skript.doc.NoDoc;
import ch.njol.skript.doc.RequiredPlugins;
import ch.njol.skript.doc.Since;
import ch.njol.skript.lang.ExpressionInfo;
import ch.njol.skript.lang.SkriptEventInfo;
import ch.njol.skript.lang.SyntaxElementInfo;
import ch.njol.skript.lang.function.Functions;
import ch.njol.skript.lang.function.JavaFunction;
import ch.njol.skript.lang.function.Parameter;
import ch.njol.skript.registrations.Classes;
import com.google.gson.JsonArray;
import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import com.google.gson.JsonParser;
import org.bukkit.Bukkit;
import org.bukkit.event.Cancellable;
import org.bukkit.event.block.BlockCanBuildEvent;
import org.bukkit.plugin.Plugin;
import org.bukkit.plugin.java.JavaPlugin;

import java.io.IOException;
import java.lang.annotation.Annotation;
import java.lang.annotation.AnnotationTypeMismatchException;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.time.Instant;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collection;
import java.util.Collections;
import java.util.HashSet;
import java.util.Iterator;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;
import java.util.TreeSet;
import java.util.logging.Logger;

/**
 * Collects the syntaxes one add-on registered, on a Skript older than 2.14 (see ../exporter for the
 * current one, whose output this one matches).
 * <p>
 * Same two steps: what Skript registers alone (the image's baseline) is subtracted, and the rest is
 * attributed to the plugin whose class loader provides the element's classes. These Skript versions
 * have no syntax origin, but record the name of the class that registered each element
 * ({@code originClassPath}): it settles most elements built on a class every add-on shares
 * ({@code SimpleEvent}). It is Skript itself when the add-on called a shortcut (registerEvent with a
 * single event class): those elements are kept, and counted in {@code stats.ambiguous}.
 * <p>
 * What only some of these versions have (structures, keywords, multi-value annotations) is read by
 * reflection.
 */
final class SyntaxExporter {

    static final int FORMAT_VERSION = 1;

    /** Skript classes add-ons register directly, without subclassing them. */
    private static final Set<String> SHARED_SKRIPT_CLASSES = new HashSet<>(Arrays.asList(
        "ch.njol.skript.lang.util.SimpleEvent",
        "ch.njol.skript.expressions.base.EventValueExpression",
        "ch.njol.skript.lang.function.SimpleJavaFunction",
        "ch.njol.skript.lang.function.JavaFunction"));

    private enum Owner { TARGET, SHARED, SKRIPT, OTHER }

    private final Logger logger;
    private final Plugin skriptPlugin = Bukkit.getPluginManager().getPlugin("Skript");
    private final List<String> warnings = new ArrayList<>();
    private Plugin target;
    private int ambiguous;
    private int skippedOther;
    private int undocumented;

    SyntaxExporter(Logger logger) {
        this.logger = logger;
    }

    // ---------------------------------------------------------------------------------------------
    // Baseline

    JsonObject baseline() {
        JsonObject root = new JsonObject();
        root.addProperty("formatVersion", FORMAT_VERSION);
        root.addProperty("skriptVersion", Skript.getVersion().toString());
        root.addProperty("minecraftVersion", minecraftVersion());
        JsonArray fingerprints = new JsonArray();
        for (String fingerprint : new TreeSet<>(allFingerprints()))
            fingerprints.add(fingerprint);
        root.add("fingerprints", fingerprints);
        logger.info("Baseline: " + fingerprints.size() + " elements registered by Skript alone");
        return root;
    }

    private Set<String> allFingerprints() {
        Set<String> all = new HashSet<>();
        for (String key : Arrays.asList("condition", "effect", "expression", "section", "structure", "event"))
            for (SyntaxElementInfo<?> info : syntaxes(key))
                all.add(fingerprint(key, info));
        for (ClassInfo<?> classInfo : Classes.getClassInfos())
            all.add(fingerprint(classInfo));
        for (JavaFunction<?> function : Functions.getJavaFunctions())
            all.add(fingerprint(function));
        return all;
    }

    private static Collection<? extends SyntaxElementInfo<?>> syntaxes(String key) {
        switch (key) {
            case "condition":
                return Skript.getConditions();
            case "effect":
                return Skript.getEffects();
            case "section":
                return Skript.getSections();
            case "event":
                return Skript.getEvents();
            case "expression":
                List<SyntaxElementInfo<?>> expressions = new ArrayList<>();
                for (Iterator<ExpressionInfo<?, ?>> it = Skript.getExpressions(); it.hasNext(); )
                    expressions.add(it.next());
                return expressions;
            default: // structures, since Skript 2.7; events are structures too, exported separately
                List<SyntaxElementInfo<?>> structures = new ArrayList<>();
                try {
                    for (Object info : (Collection<?>) Skript.class.getMethod("getStructures").invoke(null))
                        if (!(info instanceof SkriptEventInfo))
                            structures.add((SyntaxElementInfo<?>) info);
                } catch (ReflectiveOperationException ignored) {
                }
                return structures;
        }
    }

    private static String fingerprint(String key, SyntaxElementInfo<?> info) {
        return key + "|" + info.getElementClass().getName() + "|" + String.join("\u0001", info.getPatterns());
    }

    private static String fingerprint(ClassInfo<?> classInfo) {
        return "type|" + classInfo.getCodeName();
    }

    private static String fingerprint(JavaFunction<?> function) {
        return "function|" + signature(function);
    }

    // ---------------------------------------------------------------------------------------------
    // Export

    JsonObject export(String targetName, Path baselinePath) throws ExportException {
        for (Plugin plugin : Bukkit.getPluginManager().getPlugins())
            if (plugin.getName().equalsIgnoreCase(targetName))
                target = plugin;
        if (target == null)
            throw new ExportException("TARGET_NOT_FOUND", "No plugin named '" + targetName + "' is installed");
        if (!target.isEnabled())
            throw new ExportException("TARGET_NOT_ENABLED",
                "The plugin " + target.getName() + " did not enable (missing dependency, incompatible server or Skript version?): see the server log");

        Set<String> baseline = readBaseline(baselinePath);
        JsonObject root = new JsonObject();
        root.addProperty("format", "skmc-syntax-export");
        root.addProperty("formatVersion", FORMAT_VERSION);
        root.addProperty("language", "en");
        root.add("source", source());
        for (String key : Arrays.asList("condition", "effect", "expression", "section", "structure"))
            root.add(key + "s", elements(key, baseline));
        root.add("events", events(baseline));
        root.add("types", types(baseline));
        root.add("functions", functions(baseline));

        int total = 0;
        for (String category : Arrays.asList("conditions", "effects", "expressions", "sections", "structures", "events", "types", "functions"))
            total += root.getAsJsonArray(category).size();
        if (total == 0)
            warnings.add(target.getName() + " registered no syntax: does it need a plugin that is not installed?");

        JsonObject stats = new JsonObject();
        stats.addProperty("total", total);
        stats.addProperty("ambiguous", ambiguous);
        stats.addProperty("undocumented", undocumented);
        stats.addProperty("skippedFromOtherPlugins", skippedOther);
        root.add("stats", stats);
        root.add("warnings", array(warnings.toArray(new String[0])));
        logger.info("Exported " + total + " elements of " + target.getName());
        return root;
    }

    @SuppressWarnings("deprecation") // the static parser does not exist in the oldest servers' Gson
    private Set<String> readBaseline(Path path) throws ExportException {
        try {
            JsonObject root = new JsonParser()
                .parse(new String(Files.readAllBytes(path), StandardCharsets.UTF_8)).getAsJsonObject();
            String recordedFor = root.get("skriptVersion").getAsString();
            if (!recordedFor.equals(Skript.getVersion().toString()))
                throw new ExportException("BASELINE_MISMATCH",
                    "The baseline was recorded with Skript " + recordedFor + ", not " + Skript.getVersion());
            Set<String> fingerprints = new HashSet<>();
            for (JsonElement element : root.getAsJsonArray("fingerprints"))
                fingerprints.add(element.getAsString());
            return fingerprints;
        } catch (IOException | RuntimeException e) {
            throw new ExportException("BASELINE_MISSING", "Could not read the baseline " + path + ": " + e);
        }
    }

    private JsonObject source() {
        JsonObject source = new JsonObject();
        source.addProperty("plugin", target.getName());
        source.addProperty("version", target.getDescription().getVersion());
        source.addProperty("skriptVersion", Skript.getVersion().toString());
        source.addProperty("minecraftVersion", minecraftVersion());
        source.addProperty("server", Bukkit.getName() + " " + Bukkit.getVersion());
        source.addProperty("generatedAt", Instant.now().toString());
        JsonArray plugins = new JsonArray();
        for (Plugin plugin : Bukkit.getPluginManager().getPlugins())
            if (!plugin.getName().equals("SkmcSyntaxExporter"))
                plugins.add(plugin.getName() + " " + plugin.getDescription().getVersion() + (plugin.isEnabled() ? "" : " (disabled)"));
        source.add("installedPlugins", plugins);
        return source;
    }

    private static String minecraftVersion() {
        return Bukkit.getBukkitVersion().replaceFirst("-.*$", "");
    }

    // ---------------------------------------------------------------------------------------------
    // Attribution

    /** origin: name of the class that registered the element, null when unknown. */
    private Owner owner(String origin, Class<?>... classes) {
        boolean shared = false;
        boolean other = false;
        List<Class<?>> all = new ArrayList<>(Arrays.asList(classes));
        all.add(originClass(origin));
        for (Class<?> c : all) {
            if (c == null)
                continue;
            Plugin plugin = providedBy(c);
            if (plugin == target)
                return Owner.TARGET;
            if (plugin != null && plugin != skriptPlugin)
                other = true;
            if (SHARED_SKRIPT_CLASSES.contains(c.getName()))
                shared = true;
        }
        if (other)
            return Owner.OTHER;
        return shared ? Owner.SHARED : Owner.SKRIPT;
    }

    private Class<?> originClass(String name) {
        if (name == null || name.isEmpty())
            return null;
        try {
            return Class.forName(name, false, target.getClass().getClassLoader());
        } catch (ClassNotFoundException | LinkageError e) {
            return null;
        }
    }

    /**
     * The plugin that provides a class. A class an add-on generates when it starts (DiSky builds most of its
     * events so) has a class loader of its own, that belongs to no plugin: the plugin is then the one of the
     * class it extends.
     */
    private static Plugin providedBy(Class<?> c) {
        for (Class<?> current = c; current != null; current = current.getSuperclass()) {
            try {
                return JavaPlugin.getProvidingPlugin(current);
            } catch (IllegalArgumentException | IllegalStateException e) { // JDK, Bukkit, server or generated class
            }
        }
        return null;
    }

    /** True when the element belongs to the target, counting the ambiguous ones. */
    private boolean keep(Owner owner) {
        if (owner == Owner.SHARED)
            ambiguous++;
        if (owner == Owner.OTHER)
            skippedOther++;
        return owner == Owner.TARGET || owner == Owner.SHARED;
    }

    // ---------------------------------------------------------------------------------------------
    // Elements

    private JsonArray elements(String key, Set<String> baseline) {
        JsonArray array = new JsonArray();
        for (SyntaxElementInfo<?> info : syntaxes(key)) {
            Class<?> type = info.getElementClass();
            guard(type.getName(), () -> {
                if (baseline.contains(fingerprint(key, info)) || !keep(owner(info.getOriginClassPath(), type)))
                    return;
                if (type.isAnnotationPresent(NoDoc.class))
                    return;
                String[] nameValue = annotationStrings(type, Name.class);
                String name = nameValue == null || nameValue.length == 0 ? null : nameValue[0];
                boolean named = name != null && !name.trim().isEmpty();
                if (!named)
                    undocumented++;
                String[] id = annotationStrings(type, DocumentationId.class);
                JsonObject json = new JsonObject();
                json.addProperty("id", id != null && id.length > 0 ? id[0] : type.getSimpleName());
                json.addProperty("name", named ? name : humanize(type.getSimpleName()));
                json.addProperty("documented", name != null);
                json.add("description", array(annotationStrings(type, Description.class)));
                json.add("patterns", patterns(info.getPatterns()));
                json.add("examples", array(annotationStrings(type, Examples.class)));
                json.add("since", array(annotationStrings(type, Since.class)));
                json.add("requiredPlugins", array(annotationStrings(type, RequiredPlugins.class)));
                json.add("keywords", array(keywords(type)));
                json.addProperty("deprecated", type.isAnnotationPresent(Deprecated.class));
                if (info instanceof ExpressionInfo)
                    json.addProperty("returnType", typeName(((ExpressionInfo<?, ?>) info).getReturnType()));
                array.add(json);
            });
        }
        return array;
    }

    @SuppressWarnings("unchecked")
    private static String[] keywords(Class<?> type) { // @Keywords, since Skript 2.7
        try {
            return annotationStrings(type, (Class<? extends Annotation>) Class.forName("ch.njol.skript.doc.Keywords"));
        } catch (ClassNotFoundException e) {
            return null;
        }
    }

    /**
     * The value of a documentation annotation, as strings. An add-on compiled against another
     * Skript version may hold a String where this Skript declares a String[], or the reverse:
     * reading it then throws AnnotationTypeMismatchException, whose message may still carry the
     * value, "java.lang.String[1.0.0]". Null when absent or unreadable.
     */
    static String[] annotationStrings(Class<?> type, Class<? extends Annotation> annotationClass) {
        try {
            Annotation annotation = type.getAnnotation(annotationClass);
            if (annotation == null)
                return null;
            Object value = annotationClass.getMethod("value").invoke(annotation);
            if (value instanceof String[])
                return (String[]) value;
            return value instanceof String ? new String[]{(String) value} : null;
        } catch (InvocationTargetException e) {
            if (e.getCause() instanceof AnnotationTypeMismatchException) {
                String found = ((AnnotationTypeMismatchException) e.getCause()).foundType();
                String prefix = "java.lang.String[";
                if (found != null && found.startsWith(prefix) && found.endsWith("]"))
                    return new String[]{found.substring(prefix.length(), found.length() - 1)};
            }
            return null;
        } catch (ReflectiveOperationException | RuntimeException e) {
            return null;
        }
    }

    private JsonArray events(Set<String> baseline) {
        JsonArray array = new JsonArray();
        for (SkriptEventInfo<?> info : Skript.getEvents()) {
            guard(info.getElementClass().getName() + " (" + info.getName() + ")", () -> {
                if (baseline.contains(fingerprint("event", info)))
                    return;
                List<Class<?>> classes = new ArrayList<>();
                classes.add(info.getElementClass());
                classes.addAll(Arrays.asList(info.events));
                if (!keep(owner(info.getOriginClassPath(), classes.toArray(new Class<?>[0]))))
                    return;
                String[] description = info.getDescription();
                if (description == SkriptEventInfo.NO_DOC)
                    return;
                boolean documented = description != null && description.length > 0;
                if (!documented)
                    undocumented++;
                JsonObject json = new JsonObject();
                json.addProperty("id", info.getDocumentationID() != null ? info.getDocumentationID() : info.getId());
                json.addProperty("name", info.getName());
                json.addProperty("documented", documented);
                json.add("description", array(description));
                json.add("patterns", patterns(info.getPatterns()));
                json.add("examples", array(info.getExamples()));
                json.add("since", array(info.getSince() == null ? null : new String[]{info.getSince()}));
                json.add("requiredPlugins", array(info.getRequiredPlugins()));
                json.add("keywords", array(optionalStrings(info, "getKeywords")));
                boolean cancellable = false;
                for (Class<?> event : info.events)
                    if (Cancellable.class.isAssignableFrom(event) || BlockCanBuildEvent.class.isAssignableFrom(event))
                        cancellable = true;
                json.addProperty("cancellable", cancellable);
                array.add(json);
            });
        }
        return array;
    }

    private JsonArray types(Set<String> baseline) {
        JsonArray array = new JsonArray();
        for (ClassInfo<?> info : Classes.getClassInfos()) {
            guard("type " + info.getCodeName(), () -> {
                if (baseline.contains(fingerprint(info)))
                    return;
                Owner owner = owner(null, info.getC(), classOf(info.getParser()), classOf(info.getSerializer()),
                    classOf(info.getChanger()), classOf(info.getDefaultExpression()));
                if (owner != Owner.TARGET) { // a type has no shared Skript class to be built on
                    if (owner == Owner.OTHER)
                        skippedOther++;
                    return;
                }
                String docName = info.getDocName();
                if (ClassInfo.NO_DOC.equals(docName))
                    return;
                String[] usage = info.getUsage();
                JsonObject json = new JsonObject();
                json.addProperty("id", info.getDocumentationID() != null ? info.getDocumentationID() : info.getCodeName());
                json.addProperty("name", docName != null ? docName : info.getCodeName());
                json.addProperty("documented", info.getDescription() != null);
                json.add("description", array(info.getDescription()));
                json.add("patterns", usage == null || usage.length == 0 ? array(new String[]{info.getCodeName()}) : patterns(usage));
                json.add("examples", array(info.getExamples()));
                json.add("since", array(info.getSince() == null ? null : new String[]{info.getSince()}));
                json.add("requiredPlugins", array(optionalStrings(info, "getRequiredPlugins")));
                json.addProperty("codeName", info.getCodeName());
                array.add(json);
            });
        }
        return array;
    }

    private JsonArray functions(Set<String> baseline) {
        JsonArray array = new JsonArray();
        for (JavaFunction<?> function : Functions.getJavaFunctions()) {
            guard("function " + function.getName(), () -> {
                if (baseline.contains(fingerprint(function)) || !keep(owner(null, function.getClass())))
                    return;
                String[] description = function.getDescription();
                boolean documented = description != null && description.length > 0;
                if (!documented)
                    undocumented++;
                JsonObject json = new JsonObject();
                json.addProperty("id", "function_" + function.getName());
                json.addProperty("name", function.getName());
                json.addProperty("documented", documented);
                json.add("description", array(description));
                json.add("patterns", array(new String[]{signature(function)}));
                json.add("examples", array(function.getExamples()));
                json.add("since", array(function.getSince() == null ? null : new String[]{function.getSince()}));
                json.add("keywords", array(optionalStrings(function, "getKeywords")));
                ClassInfo<?> returnType = function.getReturnType();
                if (returnType != null)
                    json.addProperty("returnType", returnType.getDocName() != null ? returnType.getDocName() : returnType.getCodeName());
                array.add(json);
            });
        }
        return array;
    }

    /** "name(a: text, b: numbers) :: text", as Skript's documentation shows a function. */
    private static String signature(JavaFunction<?> function) {
        StringBuilder out = new StringBuilder(function.getName()).append('(');
        for (Parameter<?> parameter : function.getParameters())
            out.append(out.charAt(out.length() - 1) == '(' ? "" : ", ").append(parameter);
        out.append(')');
        if (function.getReturnType() != null)
            out.append(" :: ").append(function.getReturnType().getCodeName());
        return out.toString();
    }

    // ---------------------------------------------------------------------------------------------
    // Helpers

    /** Runs the export of one element: one that cannot be read is skipped, not the whole export. */
    private void guard(String what, Runnable body) {
        try {
            body.run();
        } catch (RuntimeException | LinkageError e) {
            warnings.add("Skipped " + what + ", its documentation could not be read: " + e);
        }
    }

    private static Class<?> classOf(Object value) {
        return value == null ? null : value.getClass();
    }

    /** A String[] getter only some of the supported Skript versions have. */
    private static String[] optionalStrings(Object value, String getter) {
        try {
            return (String[]) value.getClass().getMethod(getter).invoke(value);
        } catch (ReflectiveOperationException | RuntimeException e) {
            return null;
        }
    }

    private static String typeName(Class<?> type) {
        try {
            ClassInfo<?> info = Classes.getSuperClassInfo(type);
            String name = info.getDocName();
            return name == null || name.equals(ClassInfo.NO_DOC) ? info.getName().getSingular() : name;
        } catch (RuntimeException e) {
            return type.getSimpleName();
        }
    }

    /** "ExprMongoKeys" → "Mongo Keys": the name of an element without a {@code @Name}. */
    static String humanize(String className) {
        String name = className.replaceFirst("^(Expr|Eff|Cond|Sec|Evt|Struct|Event|Effect|Condition|Expression|Section)(?=[A-Z])", "");
        name = name.replaceAll("([a-z0-9])([A-Z])", "$1 $2").replaceAll("([A-Z]+)([A-Z][a-z])", "$1 $2");
        return name.trim().isEmpty() ? className : name.trim();
    }

    private static JsonArray array(String[] values) {
        JsonArray array = new JsonArray();
        for (String value : values == null ? Collections.<String>emptyList() : Arrays.asList(values))
            if (value != null && !value.trim().isEmpty())
                array.add(value);
        return array;
    }

    private static final Method CLEAN_PATTERNS;

    static {
        Method method = null;
        try { // (pattern, escape HTML), protected
            method = Documentation.class.getDeclaredMethod("cleanPatterns", String.class, boolean.class);
            method.setAccessible(true);
        } catch (ReflectiveOperationException | RuntimeException ignored) {
        }
        CLEAN_PATTERNS = method;
    }

    /** The patterns as Skript's documentation shows them (no parse marks or tags). */
    private static JsonArray patterns(String[] patterns) {
        Set<String> cleaned = new LinkedHashSet<>();
        for (String pattern : patterns) {
            String value = pattern;
            if (CLEAN_PATTERNS != null) {
                try {
                    value = (String) CLEAN_PATTERNS.invoke(null, pattern, false);
                } catch (ReflectiveOperationException | RuntimeException ignored) {
                }
            }
            // These versions link the types to their HTML page, whatever the arguments.
            cleaned.add(value.replaceAll("<a href='\\./classes\\.html#[^']*'>([^<]*)</a>", "$1").trim());
        }
        return array(cleaned.toArray(new String[0]));
    }

}
