package fr.skriptmc.exporter;

import ch.njol.skript.config.Config;
import ch.njol.skript.config.Node;
import ch.njol.skript.config.SectionNode;
import ch.njol.skript.config.SimpleNode;
import ch.njol.skript.lang.parser.ParserInstance;
import ch.njol.skript.log.LogEntry;
import ch.njol.skript.log.RetainingLogHandler;
import ch.njol.skript.log.SkriptLogger;
import com.google.gson.JsonArray;
import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import org.skriptlang.skript.lang.script.Script;
import org.skriptlang.skript.lang.structure.Structure;

import java.io.ByteArrayInputStream;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.IdentityHashMap;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.regex.Pattern;

/**
 * Reads the examples of an export with the add-on that documents them, in the same server and right after
 * the export. They are parsed, never run: no event of a script is ever registered nor called.
 * <p>
 * An example is accepted when Skript finds no error in it. Most are extracts ("send ..."): those are tried in
 * several events, first Skript's most common ones, then the add-on's own as long as there is time.
 */
final class ExampleChecker implements Work {

    static final int FORMAT_VERSION = 1;

    private static final List<String> CATEGORIES =
        List.of("conditions", "effects", "expressions", "sections", "structures", "events", "types", "functions");
    private static final int MAX_OWN_EVENTS = 60;
    private static final int MAX_ERROR = 500;

    private static final String CRASH = "Skript or the add-on failed on it: ";
    private static final Pattern COMMAND = Pattern.compile("(?m)^(command\\s+/?[^\\s:]+)");
    /** Every script that was read, and whether it had no error. Without those that made something fail. */
    private static final Map<String, Boolean> tries = new LinkedHashMap<>();
    private static int parses;
    private static long parseNanos;

    /** One way to read an example: its scripts, and the best one so far. */
    private static final class Reading {

        private final ExampleScripts scripts;
        private final boolean aboutEvents;
        private String context;
        private List<String> errors;

        private Reading(String example) {
            scripts = new ExampleScripts(example);
            aboutEvents = example.contains("event");
        }

        private boolean accepted() {
            return errors != null && errors.isEmpty();
        }

        /** Whether it may be right in another event than those it was tried in. */
        private boolean dependsOnEvent() {
            return aboutEvents || errors == null || errors.stream().anyMatch(error -> error.contains("event"));
        }

        private void tryIn(String wanted, boolean ownEvent) {
            if (accepted())
                return;
            if (ownEvent && !dependsOnEvent())
                return;
            String script = scripts.in(wanted);
            if (script == null)
                return;
            long start = System.nanoTime();
            List<String> found = parse(script);
            parseNanos += System.nanoTime() - start;
            parses++;
            if (found.stream().noneMatch(error -> error.startsWith(CRASH)))
                tries.putIfAbsent(script, found.isEmpty());
            if (errors == null || found.size() < errors.size() || context == null && found.size() == errors.size()) {
                errors = found;
                context = wanted;
            }
        }
    }

    /**
     * The examples of a syntax. An export holds either the lines of one example or several whole examples,
     * depending on the annotation the add-on used: both readings are tried.
     */
    private static final class Task {

        private final String category;
        private final int index;
        private final Reading whole;
        private final List<Reading> separate = new ArrayList<>();

        private Task(String category, int index, List<String> examples) {
            this.category = category;
            this.index = index;
            whole = new Reading(String.join("\n", examples));
            if (examples.size() > 1 && mayBeSeparate(examples))
                examples.stream().filter(example -> !example.isBlank()).forEach(example -> separate.add(new Reading(example)));
        }

        /** Lines of a single example: some are indented, or open a block that the next one goes on with. */
        private static boolean mayBeSeparate(List<String> examples) {
            return examples.stream().noneMatch(example -> example.startsWith("\t") || example.startsWith(" ")
                || !example.strip().contains("\n") && example.strip().endsWith(":"));
        }

        private boolean accepted() {
            return whole.accepted() || !separate.isEmpty() && separate.stream().allMatch(Reading::accepted);
        }

        private void tryIn(String context, boolean ownEvent) {
            whole.tryIn(context, ownEvent);
            if (whole.accepted())
                return;
            for (Reading reading : separate)
                reading.tryIn(context, ownEvent);
        }

        /**
         * @param common Whether it was tried in all of Skript's common events.
         * @param all Whether it was also tried in the add-on's.
         */
        private JsonObject result(boolean common, boolean all) {
            boolean accepted = accepted();
            Reading reading = accepted && !whole.accepted() ? separate.getFirst() : whole;
            boolean untested = !accepted && !common;
            JsonObject json = new JsonObject();
            json.addProperty("category", category); // as in the export, like the position in it
            json.addProperty("index", index);
            json.addProperty("status", accepted ? "accepted" : untested ? "untested"
                : !all && whole.dependsOnEvent() ? "unconfirmed" : "refused");
            if (reading.context != null && !untested)
                json.addProperty("context", reading.context.substring(0, reading.context.length() - 1));
            if (!accepted) {
                String error = untested ? "Out of time." : reading.errors == null ? "Nothing to read in it." : reading.errors.getFirst();
                json.addProperty("error", error.length() > MAX_ERROR ? error.substring(0, MAX_ERROR) : error);
            }
            return json;
        }
    }

    private final List<Task> tasks = new ArrayList<>();
    private final List<String> contexts = new ArrayList<>();
    private final int firstOwnEvent;
    private int context;
    private int task;
    private volatile long currentSince;

    ExampleChecker(JsonObject export) {
        contexts.add(null);
        contexts.addAll(ExampleScripts.CONTEXTS);
        firstOwnEvent = contexts.size();
        StringBuilder all = new StringBuilder();
        for (String category : CATEGORIES) {
            JsonArray items = export.getAsJsonArray(category);
            for (int i = 0; i < items.size(); i++) {
                List<String> examples = strings(items.get(i).getAsJsonObject(), "examples");
                if (String.join("", examples).isBlank())
                    continue;
                tasks.add(new Task(category, i, examples));
                all.append(String.join("\n", examples).toLowerCase(Locale.ENGLISH)).append('\n');
            }
        }
        Set<String> ownEvents = new LinkedHashSet<>();
        for (JsonElement event : export.getAsJsonArray("events")) {
            for (String pattern : strings(event.getAsJsonObject(), "patterns")) {
                String header = ExampleScripts.simplest(pattern);
                if (header != null)
                    ownEvents.add("on " + header + ":");
            }
        }
        // First those that the examples themselves use most.
        String text = all.toString();
        ownEvents.stream()
            .sorted(Comparator.comparing(header -> -text.split(Pattern.quote(header.toLowerCase(Locale.ENGLISH)), -1).length))
            .limit(MAX_OWN_EVENTS).forEach(contexts::add);
    }

    private static List<String> strings(JsonObject object, String key) {
        List<String> strings = new ArrayList<>();
        if (object.has(key))
            object.getAsJsonArray(key).forEach(value -> strings.add(value.getAsString()));
        return strings;
    }

    /** Checks examples for about {@code millis}, in every event before the next. Returns whether some are left. */
    @Override
    public boolean work(long millis) {
        long end = System.currentTimeMillis() + millis;
        while (context < contexts.size() && !tasks.isEmpty()) {
            currentSince = System.currentTimeMillis();
            Task next = tasks.get(task);
            if (!next.accepted())
                next.tryIn(contexts.get(context), context >= firstOwnEvent);
            currentSince = 0;
            if (++task == tasks.size()) {
                task = 0;
                context++;
            }
            if (System.currentTimeMillis() >= end)
                break;
        }
        return context < contexts.size() && !tasks.isEmpty();
    }

    /** How long the example being read has taken so far, in milliseconds. */
    @Override
    public long stuckFor() {
        long since = currentSince;
        return since == 0 ? 0 : System.currentTimeMillis() - since;
    }

    /** The scripts that were read and what the add-on makes of each, to compare another parser with it. */
    static JsonArray tries() {
        JsonArray array = new JsonArray();
        tries.forEach((script, accepted) -> {
            JsonObject json = new JsonObject();
            json.addProperty("script", script);
            json.addProperty("accepted", accepted);
            array.add(json);
        });
        return array;
    }

    private boolean triedIn(int task, int context) {
        return this.context > context || this.context == context && task < this.task;
    }

    /** How far it went, for the log. */
    @Override
    public String progress() {
        return "Checked " + tasks.size() + " examples, " + parses + " scripts read in " + parseNanos / 1_000_000 + " ms, "
            + Math.min(context, contexts.size()) + " of " + contexts.size() + " contexts";
    }

    /**
     * What is known now. An example is "refused" when nothing left to try may help, "unconfirmed" when time ran
     * out before it was tried in every event of the add-on.
     */
    JsonObject report() {
        JsonArray results = new JsonArray();
        for (int i = 0; i < tasks.size(); i++)
            results.add(tasks.get(i).result(triedIn(i, firstOwnEvent - 1), triedIn(i, contexts.size() - 1)));
        JsonObject root = new JsonObject();
        root.addProperty("format", "skmc-example-check");
        root.addProperty("formatVersion", FORMAT_VERSION);
        root.add("results", results);
        return root;
    }

    /** The errors of a script, found as when Skript loads one, up to the moment it would register it. */
    private static List<String> parse(String code) {
        // Many examples define the same command, which Skript may still know from the previous one.
        String suffix = "skmc" + parses;
        return check(COMMAND.matcher(code).replaceAll("$1" + suffix)).stream().map(error -> error.replace(suffix, "")).toList();
    }

    private static List<String> check(String code) {
        return check(code, () -> { });
    }

    /** The same, and does something while the structures of the script are loaded, unless it has errors. */
    static List<String> check(String code, Runnable whileLoaded) {
        ParserInstance parser = ParserInstance.get();
        List<Structure> structures = new ArrayList<>();
        List<Structure> loaded = new ArrayList<>();
        List<String> errors = new ArrayList<>();
        try (RetainingLogHandler log = SkriptLogger.startRetainingLog()) {
            try {
                Config config = new Config(new ByteArrayInputStream(code.getBytes(StandardCharsets.UTF_8)),
                    "example.sk", true, false, ":");
                parser.setActive(new Script(config, structures));
                Map<Structure, Node> nodes = new IdentityHashMap<>();
                for (Node node : config.getMainNode()) {
                    String line = node.getKey();
                    if (line == null || !(node instanceof SimpleNode || node instanceof SectionNode))
                        continue;
                    parser.setNode(node);
                    Structure structure = Structure.parse(line, node, "Can't understand this structure: " + line);
                    if (structure != null) {
                        structures.add(structure);
                        nodes.put(structure, node);
                    }
                }
                structures.sort(Comparator.comparing(Structure::getPriority));
                // All of a phase before the next, as Skript does: a function can be called above its definition.
                List<Structure> ready = new ArrayList<>();
                for (Structure structure : structures) {
                    enter(parser, structure, nodes);
                    loaded.add(structure);
                    if (structure.preLoad())
                        ready.add(structure);
                }
                for (Structure structure : ready) {
                    enter(parser, structure, nodes);
                    structure.load();
                }
                if (structures.isEmpty())
                    errors.add("Nothing in it is a structure (event, command...).");
                else if (log.getErrors().isEmpty())
                    whileLoaded.run();
            } catch (IOException | RuntimeException | LinkageError | StackOverflowError e) {
                errors.add(CRASH + e);
            } finally {
                for (Structure structure : loaded) {
                    try {
                        structure.unload();
                        structure.postUnload();
                    } catch (RuntimeException | LinkageError e) {
                        // never registered: some have nothing to undo, and complain
                    }
                }
                try {
                    parser.setInactive();
                } catch (RuntimeException e) {
                    // was not active yet
                }
            }
            for (LogEntry entry : log.getErrors())
                errors.add(entry.getMessage() == null ? "" : entry.getMessage());
        }
        return errors;
    }

    private static void enter(ParserInstance parser, Structure structure, Map<Structure, Node> nodes) {
        parser.setCurrentStructure(structure);
        parser.setNode(nodes.get(structure));
    }
}
