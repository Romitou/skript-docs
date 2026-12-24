package fr.skriptmc.exporter;

import java.util.ArrayList;
import java.util.List;
import java.util.regex.Pattern;

/** Makes whole scripts from documentation examples, which are mostly extracts. */
final class ExampleScripts {

    /** Where an extract is tried, in order: many values only exist in some events. */
    static final List<String> CONTEXTS = List.of("on load:", "on join:", "on click:", "on damage:",
        "on inventory click:", "on break:", "on chat:", "command /example <text>:");

    /** The first line of what stands on its own in a script. */
    private static final Pattern STRUCTURE = Pattern.compile(
        "(?i)^(?:on\\s|at\\s|every\\s|command\\s|(?:local\\s+)?function\\s|(?:options|variables|aliases|import)\\s*:|using\\s|auto reload).*");
    /** The lines that go on with the block before them. */
    private static final Pattern CONTINUATION = Pattern.compile("(?i)^(?:else\\b|then\\s*:|\\}).*");

    private record Run(boolean loose, List<String> lines) { }

    private final String unit;
    private final List<Run> runs = new ArrayList<>();
    private final boolean blockAtRoot;

    ExampleScripts(String example) {
        List<String> lines = example.replace("\r", "").lines().toList();
        unit = lines.stream().filter(line -> isCode(line) && !indent(line).isEmpty())
            .map(ExampleScripts::indent).findFirst().orElse("\t");
        blockAtRoot = lines.stream().anyMatch(line -> isCode(line) && indent(line).isEmpty() && line.strip().endsWith(":"));
        for (int i = 0; i < lines.size(); i++) {
            String line = lines.get(i);
            Run last = runs.isEmpty() ? null : runs.getLast();
            if (isCode(line) && (last == null || indent(line).isEmpty() && !CONTINUATION.matcher(line).matches())) {
                boolean loose = !STRUCTURE.matcher(line).matches();
                if (last == null || !loose || !last.loose())
                    runs.add(last = new Run(loose, new ArrayList<>()));
            }
            if (last == null)
                continue;
            last.lines().add(line);
            // "if player is flying:" alone: a section needs something in it.
            if (isCode(line) && line.strip().endsWith(":") && !hasBody(lines, i))
                last.lines().add(indent(line) + unit + "stop");
        }
    }

    /**
     * The script this example stands for, with its loose lines in the given context, or as it is without one.
     *
     * @return Null when it makes no sense: no loose line to put in a context, or nothing but them.
     */
    String in(String context) {
        boolean loose = runs.stream().anyMatch(Run::loose);
        // A block that looks loose may be a structure of the add-on.
        if (runs.isEmpty() || (context == null ? loose && !blockAtRoot : !loose))
            return null;
        StringBuilder script = new StringBuilder();
        for (Run run : runs) {
            String indent = "";
            if (run.loose() && context != null) {
                indent = unit;
                script.append(context).append('\n');
                if (context.startsWith("command")) {
                    script.append(unit).append("trigger:\n");
                    indent += unit;
                }
            }
            for (String line : run.lines())
                script.append(line.isBlank() ? "" : indent + line).append('\n');
        }
        return script.toString();
    }

    private static boolean hasBody(List<String> lines, int at) {
        for (String line : lines.subList(at + 1, lines.size())) {
            if (isCode(line))
                return indent(line).length() > indent(lines.get(at)).length();
        }
        return false;
    }

    private static boolean isCode(String line) {
        return !line.isBlank() && !line.strip().startsWith("#");
    }

    private static String indent(String line) {
        return line.substring(0, line.length() - line.stripLeading().length());
    }

    /**
     * The shortest text that matches a pattern: without its optional parts, with the first of each choice.
     *
     * @return Null when it needs a value (%type%), a regex, or is not understood.
     */
    static String simplest(String pattern) {
        StringBuilder text = new StringBuilder();
        int end = simplest(pattern, 0, text);
        String result = text.toString().strip().replaceAll("\\s+", " ");
        return end == pattern.length() && !result.isEmpty() ? result.replaceFirst("^on ", "") : null;
    }

    /** Appends the first choice from {@code start}. Returns where its group ends, or -1. */
    private static int simplest(String pattern, int start, StringBuilder text) {
        StringBuilder skipped = new StringBuilder();
        StringBuilder into = text;
        for (int i = start; i < pattern.length(); i++) {
            char c = pattern.charAt(i);
            switch (c) {
                case '\\' -> {
                    if (++i == pattern.length())
                        return -1;
                    into.append(pattern.charAt(i));
                }
                case '(', '[' -> {
                    StringBuilder group = new StringBuilder();
                    i = simplest(pattern, i + 1, group);
                    if (i < 0 || i >= pattern.length() || pattern.charAt(i) != (c == '(' ? ')' : ']'))
                        return -1;
                    if (c == '(')
                        into.append(group);
                }
                case ')', ']' -> {
                    return i;
                }
                case '|' -> into = skipped;
                case '%', '<' -> {
                    int close = pattern.indexOf(c == '%' ? '%' : '>', i + 1);
                    if (close < 0)
                        return -1;
                    into.append('\0');
                    i = close;
                }
                default -> into.append(c);
            }
        }
        return text.indexOf("\0") < 0 ? pattern.length() : -1;
    }
}
