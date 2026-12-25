package app.cria.android;

/** Where the sign-in is kept on the phone: a few named strings. */
public interface SessionStore {
    /** What is kept under a name, or null. */
    String get(String name);

    /** Keeps the values, all at once. A null value forgets its name. */
    void set(java.util.Map<String, String> values);
}
