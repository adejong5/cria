package app.cria.android;

/**
 * What the app remembers about its pushes. On a phone that is its own
 * preferences (PushStore); the steps that change it (PushSteps) are tested
 * with one in memory.
 */
interface PushMemory {
    /** Whether the person turned notifications on, on this phone. */
    boolean wanted();

    void setWanted(boolean wanted);

    /** The registration token Firebase last gave the app, or null. */
    String token();

    void setToken(String token);

    /** The token the server has as this app's subscription, or null: the server knows of no other. */
    String subscribed();

    void setSubscribed(String token);
}
