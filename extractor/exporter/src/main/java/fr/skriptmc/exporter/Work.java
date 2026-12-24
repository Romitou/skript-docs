package fr.skriptmc.exporter;

/** Something long, done between the ticks of the server. */
interface Work {

    /** Works for about {@code millis}. Returns whether some is left. */
    boolean work(long millis);

    /** How long the current step has taken so far, in milliseconds. */
    long stuckFor();

    /** How far it went, for the log. */
    String progress();
}
