package fr.skriptmc.exporter;

import com.google.gson.GsonBuilder;
import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import org.bukkit.Bukkit;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.event.server.ServerLoadEvent;
import org.bukkit.plugin.java.JavaPlugin;

import java.io.IOException;
import java.lang.management.ManagementFactory;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.StandardCopyOption;
import java.util.logging.Level;

/**
 * Runs once the server has finished loading (every plugin enabled, Skript done registering):
 * exports what the target add-on registered, writes the JSON file and stops the server.
 * <p>
 * Configured through the environment, set by the extractor image's entrypoint:
 * <ul>
 *     <li>{@code SKMC_EXPORT_MODE}: {@code export} (default) or {@code baseline}, which records
 *     everything registered by Skript alone (run once when the image is built).</li>
 *     <li>{@code SKMC_EXPORT_TARGET}: name of the add-on's plugin (its plugin.yml {@code name}).</li>
 *     <li>{@code SKMC_EXPORT_OUTPUT}: file to write, {@code /output/export.json} by default.</li>
 *     <li>{@code SKMC_EXPORT_BASELINE}: the baseline file, {@code /opt/skmc/baseline.json} by default.</li>
 *     <li>{@code SKMC_PROBE_SECONDS}: how long {@link SyntaxProbe} may take to complete the export, 45 by default.</li>
 *     <li>{@code SKMC_EXAMPLES_OUTPUT}: where to write what the add-on makes of its own examples
 *     ({@link ExampleChecker}), {@code examples.json} next to the export by default.</li>
 *     <li>{@code SKMC_EXAMPLES_TRIES}: where to write every script that check read, with its verdict. Not by default:
 *     it is for {@code extractor/test/reliability.py}.</li>
 *     <li>{@code SKMC_EXAMPLES_SECONDS}: how long that may take, 90 by default, 0 not to do it.</li>
 * </ul>
 * The output always gets written, even on failure: {@code {"error": {...}}} lets the scanner report
 * why instead of a bare timeout.
 */
public final class ExporterPlugin extends JavaPlugin implements Listener {

    /** How long a single step may take, before all of it is given up. */
    private static final long MAX_STEP_MILLIS = 20_000;
    /** Between two ticks: Paper stops a server that does not tick for a minute. */
    private static final long SLICE_MILLIS = 2_000;

    /**
     * When the check ends at the latest, since the JVM started: the scanner drops everything of a server that
     * outlives SCANNER_TIMEOUT (4 minutes), its export included.
     */
    private static final long MAX_UPTIME_MILLIS = 170_000;

    private boolean done;

    @Override
    public void onEnable() {
        getServer().getPluginManager().registerEvents(this, this);
    }

    @EventHandler
    public void onServerLoad(ServerLoadEvent event) {
        if (done) // reloads
            return;
        done = true;
        // One tick later: Skript finishes some registrations in tasks scheduled at startup.
        Bukkit.getScheduler().runTask(this, this::runAndStop);
    }

    private void runAndStop() {
        String mode = env("SKMC_EXPORT_MODE", "export");
        Path output = Path.of(env("SKMC_EXPORT_OUTPUT", "/output/export.json"));
        Path baseline = Path.of(env("SKMC_EXPORT_BASELINE", "/opt/skmc/baseline.json"));
        JsonObject result;
        SyntaxProbe probe = null;
        try {
            SyntaxExporter exporter = new SyntaxExporter(getLogger());
            if (mode.equals("baseline")) {
                result = exporter.baseline();
                output = baseline;
            } else {
                result = exporter.export(env("SKMC_EXPORT_TARGET", ""), baseline);
                probe = exporter.probe();
            }
        } catch (ExportException e) {
            result = error(e.code(), e.getMessage());
        } catch (Throwable t) {
            getLogger().log(Level.SEVERE, "Syntax export failed", t);
            result = error("EXPORT_CRASHED", t.toString());
        }
        write(output, result);
        if (probe == null) {
            Bukkit.shutdown();
            return;
        }
        // The export is written: whatever happens from here on, it stands.
        JsonObject export = result;
        Path exportPath = output;
        Path examplesPath = Path.of(env("SKMC_EXAMPLES_OUTPUT", output.resolveSibling("examples.json").toString()));
        run(probe, seconds("SKMC_PROBE_SECONDS", 45), () -> { }, () -> {
            write(exportPath, export);
            ExampleChecker checker = new ExampleChecker(export);
            Runnable report = () -> write(examplesPath, checker.report());
            run(checker, seconds("SKMC_EXAMPLES_SECONDS", 90), report, () -> {
                report.run();
                String tries = env("SKMC_EXAMPLES_TRIES", "");
                if (!tries.isEmpty())
                    write(Path.of(tries), ExampleChecker.tries());
                Bukkit.shutdown();
            });
        });
    }

    /**
     * Does something long between the ticks of the server, until it is done or out of time.
     *
     * @param stuck Called before the server is killed, when a single step never ends.
     */
    private void run(Work work, long seconds, Runnable stuck, Runnable then) {
        long end = Math.min(System.currentTimeMillis() + seconds * 1000,
            ManagementFactory.getRuntimeMXBean().getStartTime() + MAX_UPTIME_MILLIS);
        Thread watchdog = new Thread(() -> {
            try {
                while (System.currentTimeMillis() < end + MAX_STEP_MILLIS && work.stuckFor() < MAX_STEP_MILLIS)
                    Thread.sleep(500);
            } catch (InterruptedException e) {
                return;
            }
            // The main thread is stuck: nothing else can end the server.
            stuck.run();
            Runtime.getRuntime().halt(0);
        }, "skmc-watchdog");
        watchdog.setDaemon(true);
        watchdog.start();
        Bukkit.getScheduler().runTaskTimer(this, task -> {
            try {
                if (System.currentTimeMillis() < end && work.work(Math.min(SLICE_MILLIS, end - System.currentTimeMillis())))
                    return;
            } catch (Throwable t) {
                getLogger().log(Level.SEVERE, work.getClass().getSimpleName() + " failed", t);
            }
            task.cancel();
            watchdog.interrupt();
            getLogger().info(work.progress());
            try {
                then.run();
            } catch (Throwable t) {
                getLogger().log(Level.SEVERE, "Failed after " + work.getClass().getSimpleName(), t);
                Bukkit.shutdown();
            }
        }, 1, 1);
    }

    private static long seconds(String key, long fallback) {
        return Long.parseLong(env(key, Long.toString(fallback)));
    }

    private void write(Path output, JsonElement json) {
        try {
            Files.createDirectories(output.toAbsolutePath().getParent());
            // Never half a file, were the server to stop now.
            Path partial = output.resolveSibling(output.getFileName() + ".part");
            Files.writeString(partial, new GsonBuilder().disableHtmlEscaping().setPrettyPrinting().create().toJson(json),
                StandardCharsets.UTF_8);
            Files.move(partial, output, StandardCopyOption.REPLACE_EXISTING);
            getLogger().info("Wrote " + output);
        } catch (IOException e) {
            getLogger().log(Level.SEVERE, "Could not write " + output, e);
        }
    }

    private static JsonObject error(String code, String message) {
        JsonObject error = new JsonObject();
        error.addProperty("code", code);
        error.addProperty("message", message);
        JsonObject root = new JsonObject();
        root.add("error", error);
        return root;
    }

    private static String env(String key, String fallback) {
        String value = System.getenv(key);
        return value == null || value.isBlank() ? fallback : value.trim();
    }
}
