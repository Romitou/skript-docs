package fr.skriptmc.exporter;

import ch.njol.skript.patterns.ChoicePatternElement;
import ch.njol.skript.patterns.GroupPatternElement;
import ch.njol.skript.patterns.LiteralPatternElement;
import ch.njol.skript.patterns.OptionalPatternElement;
import ch.njol.skript.patterns.ParseTagPatternElement;
import ch.njol.skript.patterns.PatternCompiler;
import ch.njol.skript.patterns.PatternElement;
import ch.njol.skript.patterns.RegexPatternElement;
import ch.njol.skript.patterns.SkriptPattern;
import ch.njol.skript.patterns.TypePatternElement;

import java.lang.reflect.Field;
import java.util.ArrayList;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Random;
import java.util.Set;

/** Writes lines that match a pattern, with a variable for each value. */
final class PatternSamples {

    /** Where a pattern takes no variable. */
    private static final Map<String, String> LITERALS = Map.of("string", "\"x\"", "text", "\"x\"", "integer", "1", "number", "1",
        "long", "1", "boolean", "true", "timespan", "1 second", "object", "1");

    private static final Field FIRST = field(SkriptPattern.class, "first");
    private static final Field NEXT = field(PatternElement.class, "originalNext");

    private static Field field(Class<?> owner, String name) {
        try {
            Field field = owner.getDeclaredField(name);
            field.setAccessible(true);
            return field;
        } catch (ReflectiveOperationException e) {
            throw new ExceptionInInitializerError(e);
        }
    }

    private static final class Unwritable extends Exception { }

    private PatternSamples() { }

    /**
     * Different lines that match a pattern: the shortest, the longest, then some in between. The same ones each
     * time. None when it needs something that cannot be made up, a regular expression for instance.
     */
    static List<String> of(String pattern, int count) {
        return of(pattern, count, null);
    }

    /**
     * The same, with a name wherever the pattern takes one: in its regular expressions or, when it has none, as
     * its texts. None when it takes no name.
     */
    static List<String> naming(String pattern, String name, int count) {
        List<String> samples = of(pattern, count, new Name(name, false));
        samples.removeIf(sample -> !sample.contains(name));
        if (samples.isEmpty()) {
            samples = of(pattern, count, new Name(name, true));
            samples.removeIf(sample -> !sample.contains(name));
        }
        return samples;
    }

    private record Name(String name, boolean asText) { }

    private static List<String> of(String pattern, int count, Name name) {
        Set<String> samples = new LinkedHashSet<>();
        PatternElement first;
        try {
            first = (PatternElement) FIRST.get(PatternCompiler.compile(pattern));
        } catch (ReflectiveOperationException | RuntimeException e) {
            return List.of();
        }
        Random random = new Random(pattern.hashCode());
        for (int i = 0; i < count * 3 && samples.size() < count; i++) {
            StringBuilder line = new StringBuilder();
            try {
                write(first, line, i, random, name);
            } catch (Unwritable e) {
                continue;
            } catch (ReflectiveOperationException e) {
                return List.of();
            }
            String sample = line.toString().strip().replaceAll("\\s+", " ");
            if (!sample.isEmpty())
                samples.add(sample);
        }
        return new ArrayList<>(samples);
    }

    private static void write(PatternElement first, StringBuilder line, int mode, Random random, Name name) throws Unwritable, ReflectiveOperationException {
        for (PatternElement element = first; element != null; element = (PatternElement) NEXT.get(element)) {
            switch (element) {
                case LiteralPatternElement literal -> line.append(literal.toString().replaceAll("\\\\(.)", "$1"));
                case GroupPatternElement group -> write(group.getPatternElement(), line, mode, random, name);
                case OptionalPatternElement optional -> {
                    if (mode == 0 ? false : mode == 1 || random.nextBoolean())
                        write(optional.getPatternElement(), line, mode, random, name);
                }
                case ChoicePatternElement choice -> {
                    List<PatternElement> choices = choice.getPatternElements();
                    int chosen = mode == 0 ? 0 : mode == 1 ? choices.size() - 1 : random.nextInt(choices.size());
                    write(choices.get(chosen), line, mode, random, name);
                }
                case TypePatternElement type -> line.append(name != null && name.asText() && isText(type) ? '"' + name.name() + '"' : value(type));
                case RegexPatternElement regex when name != null -> {
                    // written <...> by itself
                    if (!name.name().matches(regex.toString().replaceAll("^<|>$", "")))
                        throw new Unwritable();
                    line.append(name.name());
                }
                case ParseTagPatternElement ignored -> { }
                default -> throw new Unwritable();
            }
        }
    }

    private static boolean isText(TypePatternElement type) {
        return type.toString().replaceAll("[%*~-]|@.*", "").matches("strings?");
    }

    private static String value(TypePatternElement type) throws Unwritable {
        String text = type.toString(); // %-*string%
        if (!text.contains("*"))
            return "{_x}";
        for (String name : text.replaceAll("[%*~-]|@.*", "").split("/")) {
            String literal = LITERALS.get(name.replaceFirst("s$", ""));
            if (literal != null)
                return literal;
        }
        throw new Unwritable();
    }
}
