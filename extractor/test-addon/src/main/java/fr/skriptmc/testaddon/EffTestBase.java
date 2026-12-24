package fr.skriptmc.testaddon;

import ch.njol.skript.lang.Effect;
import ch.njol.skript.lang.Expression;
import ch.njol.skript.lang.SkriptParser.ParseResult;
import ch.njol.util.Kleenean;
import org.bukkit.event.Event;

/**
 * What {@link EffTestGenerated} extends.
 */
public abstract class EffTestBase extends Effect {

    @Override
    public boolean init(Expression<?>[] expressions, int matchedPattern, Kleenean isDelayed, ParseResult parseResult) {
        return true;
    }

    @Override
    protected void execute(Event event) {
    }

    @Override
    public String toString(Event event, boolean debug) {
        return "skmc test generated";
    }
}
