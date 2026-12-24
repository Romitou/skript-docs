package fr.skriptmc.exporter;

import ch.njol.skript.classes.Changer.ChangeMode;
import ch.njol.skript.classes.ClassInfo;
import ch.njol.skript.classes.Parser;
import ch.njol.skript.command.ScriptCommandEvent;
import ch.njol.skript.config.Config;
import ch.njol.skript.doc.DocumentationIdProvider;
import ch.njol.skript.lang.EffectSection;
import ch.njol.skript.lang.Expression;
import ch.njol.skript.expressions.base.EventValueExpression;
import ch.njol.skript.expressions.base.SectionExpression;
import ch.njol.skript.lang.Section;
import ch.njol.skript.lang.ParseContext;
import ch.njol.skript.lang.SkriptParser;
import ch.njol.skript.lang.SyntaxElement;
import ch.njol.skript.lang.function.FunctionEvent;
import ch.njol.skript.lang.TriggerSection;
import ch.njol.skript.lang.parser.ParserInstance;
import ch.njol.skript.log.RetainingLogHandler;
import ch.njol.skript.log.SkriptLogger;
import ch.njol.skript.registrations.Classes;
import ch.njol.skript.util.Utils;
import com.google.gson.JsonArray;
import com.google.gson.JsonObject;
import org.bukkit.event.Event;
import org.skriptlang.skript.bukkit.registration.BukkitSyntaxInfos;
import org.skriptlang.skript.lang.script.Script;
import org.skriptlang.skript.lang.converter.Converters;
import org.skriptlang.skript.registration.SyntaxInfo;

import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.Collection;
import java.util.HashSet;
import java.util.Iterator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Queue;
import java.util.Set;
import java.util.TreeMap;
import java.util.TreeSet;
import java.util.function.BooleanSupplier;
import java.util.function.Supplier;

/**
 * Finds out what a parser needs and the patterns do not tell, for one that does not have the add-on: which events
 * a syntax works in, which values an event has, whether an expression gives one value, what it can be changed to.
 * <p>
 * Skript's own registries give some of it. The rest is only in the code of the syntaxes: lines made from their
 * patterns ({@link PatternSamples}) are parsed with them, in one event after the other. Nothing is run. What was
 * not found out is left out, never guessed. All of it goes in the {@code parsing} field of the exported elements.
 */
final class SyntaxProbe implements Work {

    /** An exported element and what it was registered with. */
    record Subject(JsonObject json, SyntaxInfo<?> info) { }

    /** Where a line is parsed: the events of one or several event syntaxes. */
    private record Place(List<String> ids, String name, Class<? extends Event>[] events) { }

    private static final int SAMPLES = 6;
    /** For the search of the events a syntax works in, where each one is parsed hundreds of times. */
    private static final int MAX_SEARCH_LINES = 4;
    private static final int MAX_CONSTANTS = 500;
    /** Written nowhere: a syntax that only accepts it once a structure declares it looks names up. */
    private static final String NAME = "Skmcname";
    /** What may be under a structure that declares a name, for its fields to have that name too. */
    private static final List<String> BODIES = List.of("\n\t" + NAME + ": object", "\n\tpublic " + NAME + ": object",
        "\n\tpublic static " + NAME + ": object", "");
    private static final String LOAD = "script_loadunload";

    private final Queue<BooleanSupplier> steps = new ArrayDeque<>();
    private final Script script = new Script(new Config("probe.sk", null), List.of());
    private final List<Place> places = new ArrayList<>();
    private Place load;
    /** Those of the add-on: never parsed, they only stand for themselves. */
    private final List<TriggerSection> sections = new ArrayList<>();
    private List<TriggerSection> currentSections = List.of();
    private volatile long currentSince;
    private final Map<String, Integer> failures = new TreeMap<>();
    private int parses, restricted, unknown;

    @SuppressWarnings("unchecked")
    SyntaxProbe(List<Subject> subjects, Map<ClassInfo<?>, JsonObject> types, Collection<BukkitSyntaxInfos.Event<?>> skriptEvents) {
        Map<Set<Class<?>>, Place> byEvents = new LinkedHashMap<>();
        addPlace(byEvents, "skript:#command", "command", List.of(ScriptCommandEvent.class));
        addPlace(byEvents, "skript:#function", "function", List.of(FunctionEvent.class));
        int event = 0;
        for (Subject subject : subjects) {
            if (subject.info() instanceof BukkitSyntaxInfos.Event<?> info)
                addPlace(byEvents, "#" + event++, info.name(), info.events());
        }
        for (BukkitSyntaxInfos.Event<?> info : skriptEvents) {
            String id;
            try {
                id = DocumentationIdProvider.getId(info);
            } catch (RuntimeException e) {
                continue;
            }
            addPlace(byEvents, "skript:" + id, info.name(), info.events());
            if (id.equals(LOAD))
                load = byEvents.get(Set.copyOf(info.events()));
        }
        places.addAll(byEvents.values());

        for (Subject subject : subjects)
            steps.add(once(() -> describe(subject)));
        for (Subject subject : subjects) {
            if (Section.class.isAssignableFrom(subject.info().type()))
                steps.add(once(() -> sections.add((TriggerSection) subject.info().instance())));
        }
        for (Subject subject : subjects) {
            if (subject.info() instanceof BukkitSyntaxInfos.Event<?> info)
                steps.add(once(() -> values(subject.json(), info)));
        }
        types.forEach((type, json) -> steps.add(once(() -> events(json, type))));
        for (Subject subject : subjects) {
            SyntaxInfo<?> info = subject.info();
            if (load != null && !(info instanceof SyntaxInfo.Structure<?>) && !(info instanceof BukkitSyntaxInfos.Event<?>)
                && !Section.class.isAssignableFrom(info.type()) && !SectionExpression.class.isAssignableFrom(info.type()))
                steps.add(once(() -> probe(subject)));
        }
        List<String> structures = subjects.stream().map(Subject::info).filter(SyntaxInfo.Structure.class::isInstance)
            .flatMap(info -> info.patterns().stream()).toList();
        for (Subject subject : subjects) {
            SyntaxInfo<?> info = subject.info();
            if (load != null && !structures.isEmpty() && !(info instanceof SyntaxInfo.Structure<?>)
                && !(info instanceof BukkitSyntaxInfos.Event<?>) && !Section.class.isAssignableFrom(info.type()))
                steps.add(once(() -> declared(subject, structures)));
        }
    }

    @SuppressWarnings("unchecked")
    private static void addPlace(Map<Set<Class<?>>, Place> places, String id, String name, Collection<Class<? extends Event>> events) {
        if (!events.isEmpty())
            places.computeIfAbsent(Set.copyOf(events), key -> new Place(new ArrayList<>(), name, events.toArray(new Class[0]))).ids().add(id);
    }

    private static BooleanSupplier once(Runnable step) {
        return () -> {
            step.run();
            return true;
        };
    }

    // ---------------------------------------------------------------------------------------------
    // Work

    @Override
    public boolean work(long millis) {
        long end = System.currentTimeMillis() + millis;
        while (!steps.isEmpty()) {
            currentSince = System.currentTimeMillis();
            boolean done;
            try {
                done = steps.peek().getAsBoolean();
            } catch (RuntimeException | LinkageError | StackOverflowError | AssertionError e) {
                done = true; // left unknown
                failures.merge(e.toString(), 1, Integer::sum);
            }
            currentSince = 0;
            if (done)
                steps.poll();
            if (System.currentTimeMillis() >= end)
                break;
        }
        return !steps.isEmpty();
    }

    @Override
    public long stuckFor() {
        long since = currentSince;
        return since == 0 ? 0 : System.currentTimeMillis() - since;
    }

    @Override
    public String progress() {
        return "Probed the syntaxes: " + parses + " lines read, " + restricted + " only work in some events, " + unknown
            + " could not be tried, " + steps.size() + " steps left" + (failures.isEmpty() ? "" : ", failures: " + failures);
    }

    // ---------------------------------------------------------------------------------------------
    // What the registries tell

    private static void describe(Subject subject) {
        JsonObject parsing = new JsonObject();
        subject.json().add("parsing", parsing);
        JsonArray patterns = new JsonArray();
        for (String pattern : subject.info().patterns()) {
            JsonObject json = new JsonObject();
            json.addProperty("pattern", pattern);
            patterns.add(json);
        }
        parsing.add("patterns", patterns);
        Class<?> type = subject.info().type();
        if (Section.class.isAssignableFrom(type))
            parsing.addProperty("body", EffectSection.class.isAssignableFrom(type) ? "optional" : "required");
        else if (SectionExpression.class.isAssignableFrom(type))
            parsing.addProperty("body", "optional");
        if (subject.info() instanceof SyntaxInfo.Expression<?, ?> expression)
            parsing.addProperty("returns", codeName(expression.returnType()));
    }

    /** What the values of a type can be made from, and used as. */
    static JsonObject describe(ClassInfo<?> type) {
        JsonObject parsing = new JsonObject();
        parsing.addProperty("literals", type.getParser() != null && type.getParser().canParse(ParseContext.DEFAULT));
        JsonArray from = new JsonArray();
        JsonArray to = new JsonArray();
        for (ClassInfo<?> other : Classes.getClassInfos()) {
            if (other == type || other.getC() == Object.class)
                continue;
            boolean special = type.getC().isAssignableFrom(other.getC());
            if (special || Converters.converterExists(other.getC(), type.getC()))
                from.add(other.getCodeName());
            // a value of a type may be one of a more special type
            if (special || other.getC().isAssignableFrom(type.getC()) || Converters.converterExists(type.getC(), other.getC()))
                to.add(other.getCodeName());
        }
        JsonArray constants = constants(type);
        if (!constants.isEmpty())
            parsing.add("constants", constants);
        parsing.add("from", from);
        parsing.add("to", to);
        return parsing;
    }

    /** How the values of a type that has a fixed list of them are written, when it says so. */
    @SuppressWarnings("unchecked")
    private static JsonArray constants(ClassInfo<?> info) {
        ClassInfo<Object> type = (ClassInfo<Object>) info;
        JsonArray constants = new JsonArray();
        Parser<?> parser = type.getParser();
        if (parser == null || !parser.canParse(ParseContext.DEFAULT))
            return constants;
        Set<String> names = new TreeSet<>();
        try (RetainingLogHandler ignored = SkriptLogger.startRetainingLog()) {
            Iterator<?> values = type.getC().isEnum() ? List.of(type.getC().getEnumConstants()).iterator()
                : type.getSupplier() != null ? type.getSupplier().get() : List.of().iterator();
            for (int i = 0; i < MAX_CONSTANTS && values.hasNext(); i++) {
                Object value = values.next();
                Set<String> candidates = new TreeSet<>();
                candidates.add(((Parser<Object>) parser).toString(value, 0));
                if (value instanceof Enum<?> constant)
                    candidates.addAll(List.of(constant.name(), constant.name().toLowerCase(Locale.ENGLISH).replace('_', ' ')));
                for (String name : candidates) {
                    if (parser.parse(name, ParseContext.DEFAULT) != null)
                        names.add(name.toLowerCase(Locale.ENGLISH));
                }
            }
        } catch (RuntimeException | LinkageError e) {
            // what was found is still right
        }
        names.forEach(constants::add);
        return constants;
    }

    private static String codeName(Class<?> type) {
        String name = Classes.getSuperClassInfo(type.isArray() ? type.getComponentType() : type).getCodeName();
        return type.isArray() ? Utils.toEnglishPlural(name) : name;
    }

    /** The types {@code x} for which "event-x" is a value of the event. */
    @SuppressWarnings("unchecked")
    private void values(JsonObject json, BukkitSyntaxInfos.Event<?> info) {
        Place place = new Place(List.of(), info.name(), info.events().toArray(new Class[0]));
        JsonArray values = new JsonArray();
        for (ClassInfo<?> type : Classes.getClassInfos()) {
            if (Boolean.TRUE.equals(in(place, () -> new EventValueExpression<>(type.getC()).init())))
                values.add(type.getCodeName());
            if (Boolean.TRUE.equals(in(place, () -> new EventValueExpression<>(type.getC().arrayType()).init())))
                values.add(Utils.toEnglishPlural(type.getCodeName()));
        }
        json.getAsJsonObject("parsing").add("values", values);
    }

    // ---------------------------------------------------------------------------------------------
    // What only their code tells

    /** The events of Skript in which "event-x" is a value, for a type x of the add-on. */
    private void events(JsonObject json, ClassInfo<?> type) {
        JsonArray events = new JsonArray();
        for (Place place : places) {
            if (!Boolean.TRUE.equals(in(place, () -> new EventValueExpression<>(type.getC()).init())))
                continue;
            place.ids().stream().filter(id -> id.startsWith("skript:")).forEach(events::add);
        }
        json.getAsJsonObject("parsing").add("events", events);
    }

    private void probe(Subject subject) {
        List<String> patterns = List.copyOf(subject.info().patterns());
        List<List<String>> lines = new ArrayList<>();
        for (String pattern : patterns)
            lines.add(PatternSamples.of(pattern, SAMPLES));
        if (learn(subject, lines, load))
            return;
        // Refused when a script loads: it may work in other events.
        List<String> search = new ArrayList<>();
        for (int i = 0; i < SAMPLES && search.size() < MAX_SEARCH_LINES; i++) {
            for (List<String> samples : lines) {
                if (i < samples.size() && search.size() < MAX_SEARCH_LINES)
                    search.add(samples.get(i));
            }
        }
        if (search.isEmpty()) {
            unknown++;
            return;
        }
        List<Place> works = new ArrayList<>();
        int[] next = {0};
        steps.add(() -> {
            Place place = places.get(next[0]);
            for (String line : search) {
                if (parse(subject.info(), line, place) != null) {
                    works.add(place);
                    break;
                }
            }
            if (++next[0] < places.size())
                return false;
            JsonArray ids = new JsonArray();
            if (works.isEmpty()) {
                if (search.stream().noneMatch(line -> worksInSection(subject.info(), line))) {
                    unknown++; // it needs something else
                    return true;
                }
                restricted++;
                ids.add("skript:#section");
                subject.json().getAsJsonObject("parsing").add("onlyIn", ids);
                return true;
            }
            restricted++;
            works.forEach(found -> found.ids().forEach(ids::add));
            subject.json().getAsJsonObject("parsing").add("onlyIn", ids);
            learn(subject, lines, works.getFirst());
            return true;
        });
    }

    /** Whether it can be used under a section of the add-on, while it cannot in any event. */
    private boolean worksInSection(SyntaxInfo<?> info, String line) {
        for (TriggerSection section : sections) {
            currentSections = List.of(section);
            try {
                if (parse(info, line, load) != null)
                    return true;
            } finally {
                currentSections = List.of();
            }
        }
        return false;
    }

    /** Finds the patterns whose name has to be declared by a structure of the add-on: "new instance of <name>". */
    private void declared(Subject subject, List<String> structures) {
        JsonArray patterns = subject.json().getAsJsonObject("parsing").getAsJsonArray("patterns");
        for (int i = 0; i < patterns.size(); i++) {
            JsonObject json = patterns.get(i).getAsJsonObject();
            List<String> lines = PatternSamples.naming(json.get("pattern").getAsString(), NAME, SAMPLES);
            if (lines.isEmpty() || accepts(subject.info(), lines))
                continue;
            boolean[] accepted = {false};
            for (String structure : structures) {
                for (String header : PatternSamples.naming(structure, NAME, 1)) {
                    for (String body : BODIES) {
                        if (!accepted[0])
                            ExampleChecker.check(header + ":" + body + "\n", () -> accepted[0] = accepts(subject.info(), lines));
                    }
                }
            }
            if (accepted[0])
                json.addProperty("declared", true);
        }
    }

    private boolean accepts(SyntaxInfo<?> info, List<String> lines) {
        return lines.stream().anyMatch(line -> parse(info, line, load) != null);
    }

    /** Parses lines in a place, and records what the parsed expressions say of themselves. */
    private boolean learn(Subject subject, List<List<String>> lines, Place place) {
        JsonObject parsing = subject.json().getAsJsonObject("parsing");
        Map<String, Set<String>> changers = new TreeMap<>();
        boolean understood = false;
        boolean changersKnown = false;
        for (int i = 0; i < lines.size(); i++) {
            Set<Boolean> single = new HashSet<>();
            for (String line : lines.get(i)) {
                SyntaxElement element = parse(subject.info(), line, place);
                if (element == null)
                    continue;
                understood = true;
                if (!(element instanceof Expression<?> expression))
                    break; // nothing more to learn
                try {
                    single.add(expression.isSingle());
                } catch (RuntimeException | LinkageError e) {
                    single.addAll(List.of(true, false));
                }
                changersKnown |= changers(expression, place, changers);
            }
            if (single.size() == 1)
                parsing.getAsJsonArray("patterns").get(i).getAsJsonObject().addProperty("single", single.iterator().next());
        }
        if (changersKnown) {
            JsonObject json = new JsonObject();
            changers.forEach((mode, types) -> {
                JsonArray array = new JsonArray();
                types.forEach(array::add);
                json.add(mode, array);
            });
            parsing.add("changers", json);
        }
        return understood;
    }

    private boolean changers(Expression<?> expression, Place place, Map<String, Set<String>> changers) {
        return in(place, () -> {
            for (ChangeMode mode : ChangeMode.values()) {
                Class<?>[] types = expression.acceptChange(mode);
                if (types == null)
                    continue;
                Set<String> names = changers.computeIfAbsent(mode.name().toLowerCase(Locale.ENGLISH), key -> new TreeSet<>());
                for (Class<?> type : types)
                    names.add(codeName(type));
            }
            return true;
        }) != null;
    }

    @SuppressWarnings({"unchecked", "rawtypes"})
    private SyntaxElement parse(SyntaxInfo<?> info, String line, Place place) {
        parses++;
        return in(place, () -> (SyntaxElement) SkriptParser.parse(line, (Iterator) List.of(info).iterator(), null));
    }

    /** Runs a part of the parsing as in a script, in the given event. Null when it fails. */
    private <T> T in(Place place, Supplier<T> action) {
        ParserInstance parser = ParserInstance.get();
        boolean active = parser.isActive(); // a script of ExampleChecker
        try (RetainingLogHandler ignored = SkriptLogger.startRetainingLog()) {
            if (!active)
                parser.setActive(script);
            try {
                parser.setCurrentEvent(place.name(), place.events());
                if (!currentSections.isEmpty())
                    parser.setCurrentSections(new ArrayList<>(currentSections));
                return action.get();
            } catch (RuntimeException | LinkageError | StackOverflowError | AssertionError e) {
                return null;
            } finally {
                parser.deleteCurrentEvent();
                if (!active)
                    parser.setInactive();
            }
        }
    }
}
