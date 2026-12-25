package app.cria.android;

/** Where the sign-in is kept on the phone: a few named strings. */
public interface SessionStore {
    /** What is kept under a name, or null. */
    String get(String name);

    /** The values could not be written: the phone's storage failed. */
    final class NotKept extends java.io.IOException {

        public NotKept() {
            super("The sign-in could not be written to the phone's storage");
        }
    }

    /**
     * Keeps the values, all at once. A null value forgets its name. Throws
     * NotKept when they are not written to the phone's storage: get gives
     * them all the same until the app starts again.
     */
    void set(java.util.Map<String, String> values) throws NotKept;

    /**
     * Forgets everything, by whatever means the storage has left: for a
     * sign-in that has to go when writing failed. Throws NotKept when
     * that fails too.
     */
    void wipe() throws NotKept;
}
