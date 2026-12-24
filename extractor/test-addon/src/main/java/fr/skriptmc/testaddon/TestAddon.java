package fr.skriptmc.testaddon;

import ch.njol.skript.Skript;
import ch.njol.skript.classes.ClassInfo;
import ch.njol.skript.lang.Effect;
import ch.njol.skript.lang.ExpressionType;
import ch.njol.skript.lang.util.SimpleEvent;
import ch.njol.skript.registrations.Classes;
import com.destroystokyo.paper.event.player.PlayerJumpEvent;
import org.bukkit.plugin.java.JavaPlugin;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;

/**
 * Registers a few syntaxes the old way (Skript.register*, still what most add-ons do), each
 * covering a case of the exporter's attribution: an annotated effect, an expression without
 * documentation, an event on Skript's shared SimpleEvent class with a Paper event, a type, and an effect
 * whose class is generated when the add-on starts.
 */
@SuppressWarnings({"deprecation", "removal"})
public final class TestAddon extends JavaPlugin {

    @Override
    public void onEnable() {
        Skript.registerAddon(this);
        Classes.registerClass(new ClassInfo<>(TestThing.class, "skmctestthing")
            .user("skmc ?test ?things?")
            .name("Skmc Test Thing")
            .description("A thing of the test add-on.")
            .since("1.0"));
        Skript.registerEffect(EffTestShout.class, "skmc test shout %string%");
        Skript.registerExpression(ExprTestAnswer.class, Long.class, ExpressionType.SIMPLE, "[the] skmc test answer");
        Skript.registerEvent("Skmc test jump", SimpleEvent.class, PlayerJumpEvent.class, "skmc test jump")
            .description("When a player jumps (test add-on).")
            .examples("on skmc test jump:", "\tskmc test shout 5") // wrong on purpose: 5 is no text
            .since("1.1");
        Skript.registerEffect(generatedEffect(), "skmc test generated");
    }

    /** {@link EffTestGenerated}, defined by a class loader that is not the plugin's (as ByteBuddy does). */
    private Class<? extends Effect> generatedEffect() {
        String name = EffTestGenerated.class.getName();
        ByteArrayOutputStream bytes = new ByteArrayOutputStream();
        try (InputStream in = getResource(name.replace('.', '/') + ".class")) {
            byte[] buffer = new byte[4096];
            for (int read; (read = in.read(buffer)) != -1; )
                bytes.write(buffer, 0, read);
        } catch (IOException e) {
            throw new IllegalStateException(e);
        }
        return new ClassLoader(getClassLoader()) {
            Class<?> define() {
                return defineClass(name, bytes.toByteArray(), 0, bytes.size());
            }
        }.define().asSubclass(Effect.class);
    }

    public static final class TestThing {
    }
}
