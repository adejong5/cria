package app.cria.android;

/**
 * What the app does about its subscription at the server, and what it
 * keeps of that: turning on, the server's code, a new token from Firebase,
 * leaving. They come from several threads (the pages, Firebase's service,
 * a sign-out), so everything that is kept is changed under one lock, and
 * the server is asked by one at a time under another, which leaving does
 * not take: a sign-out never waits for a request, and a request that comes
 * back to a phone that has left keeps nothing.
 */
final class PushSteps {

    /** Held while the server is asked, one at a time: the pages and Firebase may both ask. */
    private static final Object ASKING = new Object();
    /** Held while what is kept is read to decide, and changed. */
    private static final Object KEPT = new Object();

    private final PushMemory store;
    private final CriaApi api;
    private final String label;
    /** Tells the pages that the server has this app's subscription now. */
    private final Runnable subscribed;

    PushSteps(PushMemory store, CriaApi api, String label, Runnable subscribed) {
        this.store = store;
        this.api = api;
        this.label = label;
        this.subscribed = subscribed;
    }

    /** The person wants notifications on this phone from now on. Gives whether they did before. */
    boolean want() {
        synchronized (KEPT) {
            boolean before = store.wanted();
            store.setWanted(true);
            return before;
        }
    }

    /** The token the server has as this phone's subscription, while notifications are wanted; or null. */
    String on() {
        synchronized (KEPT) {
            String token = store.token();
            return store.wanted() && token != null && token.equals(store.subscribed()) ? token : null;
        }
    }

    /**
     * Tells the server the app's token. A phone that doesn't want
     * notifications, or stops wanting them meanwhile, has nothing told or
     * kept.
     */
    CriaApi.Subscribing subscribe(String token) {
        synchronized (ASKING) {
            synchronized (KEPT) {
                if (!store.wanted()) {
                    // Turned off, or signed out, since this was asked for.
                    return CriaApi.Subscribing.FAILED;
                }
                store.setToken(token);
            }
            CriaApi.Subscribing how = api.subscribe(token, label);
            synchronized (KEPT) {
                // The phone left while the server was asked: what leaving
                // cleared stays cleared, and the token it gave back to
                // Firebase is not kept as subscribed.
                if (!store.wanted() || !token.equals(store.token())) {
                    return how;
                }
                if (how == CriaApi.Subscribing.ON) {
                    store.setSubscribed(token);
                } else if (!token.equals(store.subscribed())) {
                    // The server has no subscription for this token yet.
                    store.setSubscribed(null);
                }
            }
            return how;
        }
    }

    /**
     * The server's code came: it is sent back, as whoever is signed in. The
     * server takes it only from the person and the sign-in that asked for
     * it, so a code someone else had sent to this phone subscribes nothing.
     */
    void confirm(String code) {
        synchronized (ASKING) {
            String token;
            synchronized (KEPT) {
                token = store.token();
                if (!store.wanted() || token == null || code.isEmpty()) {
                    return;
                }
            }
            if (api.confirm(token, code) != CriaApi.Outcome.OK) {
                return;
            }
            synchronized (KEPT) {
                // As in subscribe: nothing is kept for a phone that left meanwhile.
                if (!store.wanted() || !token.equals(store.token())) {
                    return;
                }
                store.setSubscribed(token);
            }
            subscribed.run();
        }
    }

    /**
     * Firebase made the app a new token. It is told to the server from
     * here when it takes the place of one the server has as this phone's
     * subscription, which gets nothing any more. Not the first token of a
     * phone that is turning notifications on: whoever turned them on asked
     * Firebase for it and tells the server itself, and a second telling
     * would be refused as too soon after the first, and be taken for a
     * failure. A phone that doesn't want notifications keeps no token.
     */
    void newToken(String token) {
        synchronized (KEPT) {
            if (!store.wanted()) {
                return;
            }
            if (!replaces(store.subscribed(), token)) {
                store.setToken(token);
                return;
            }
        }
        subscribe(token);
    }

    static boolean replaces(String subscribed, String token) {
        return subscribed != null && !subscribed.equals(token);
    }

    /**
     * Notifications are off on this phone from now on: nothing is wanted,
     * and no token is kept. Gives whether there was anything to give back
     * to Firebase: an app that never had notifications on has no token.
     */
    boolean leave() {
        synchronized (KEPT) {
            boolean had = store.wanted() || store.token() != null;
            store.setWanted(false);
            store.setSubscribed(null);
            store.setToken(null);
            return had;
        }
    }
}
