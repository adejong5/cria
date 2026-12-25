package app.cria.android;

import android.content.Context;
import android.os.Build;
import com.google.firebase.FirebaseApp;
import com.google.firebase.messaging.FirebaseMessaging;

/**
 * Subscribing the app to pushes, for its pages (NativePlugin) and for
 * Firebase's news (MessagingService). The server shows that a token is the
 * app's own by sending a code to it, which the app sends back: see
 * pkg/cria/push/fcm.go.
 */
final class Pushes {

    private Pushes() {}

    /**
     * Whether this build can get pushes at all: it was built with a
     * Firebase project's file (google-services.json). Without one the app
     * works, without notifications.
     */
    static boolean available(Context context) {
        return !FirebaseApp.getApps(context).isEmpty();
    }

    /** The id of the Firebase project the app was built for, or null. Only that project's server can reach it. */
    static String project(Context context) {
        return available(context) ? FirebaseApp.getInstance().getOptions().getProjectId() : null;
    }

    /** A name for the phone, for the list of subscriptions. */
    static String label() {
        String maker = Build.MANUFACTURER == null ? "" : Build.MANUFACTURER;
        String model = Build.MODEL == null ? "" : Build.MODEL;
        String name = model.toLowerCase(java.util.Locale.ROOT).startsWith(maker.toLowerCase(java.util.Locale.ROOT)) ? model : (maker + " " + model).trim();
        return name.isEmpty() ? "Android" : name;
    }

    /**
     * Held while the server is asked (subscribe, confirm), one at a time:
     * the pages and Firebase may both ask. What is kept (PushStore) is
     * changed under the lock of this class, by them and by leave.
     */
    private static final Object ASKING = new Object();

    /** Bytes as hex, in lower case. */
    static String hex(byte[] bytes) {
        StringBuilder hex = new StringBuilder();
        for (byte b : bytes) {
            hex.append(String.format("%02x", b));
        }
        return hex.toString();
    }

    /** What the server lists a token's subscription by: its SHA-256, in hex. */
    static String shownAs(String token) {
        try {
            return hex(java.security.MessageDigest.getInstance("SHA-256").digest(token.getBytes(java.nio.charset.StandardCharsets.UTF_8)));
        } catch (java.security.NoSuchAlgorithmException e) {
            throw new IllegalStateException(e);
        }
    }

    /**
     * Whether a token Firebase just made is told to the server from here:
     * when it takes the place of one the server has as this phone's
     * subscription, which gets nothing any more. Not the first token of a
     * phone that is turning notifications on: the one who turned them on
     * asked Firebase for it and tells the server itself, and a second
     * telling would be refused as too soon after the first, and be taken
     * for a failure.
     */
    static boolean replaces(boolean wanted, String subscribed, String token) {
        return wanted && subscribed != null && !subscribed.equals(token);
    }

    /**
     * Tells the server the app's token. Whether the person wants
     * notifications on this phone is for whoever calls to know: the pages
     * when they turn them on, and Firebase's new token only when they are
     * wanted (MessagingService). A phone that doesn't want them, or stops
     * wanting them meanwhile, has nothing told or kept.
     */
    static CriaApi.Subscribing subscribe(Context context, String token) {
        PushStore store = new PushStore(context);
        synchronized (ASKING) {
            synchronized (Pushes.class) {
                if (!store.wanted()) {
                    // Turned off, or signed out, since this was asked for.
                    return CriaApi.Subscribing.FAILED;
                }
                store.setToken(token);
            }
            CriaApi api = new CriaApi(Sessions.of(context), Sessions.http());
            CriaApi.Subscribing how = api.subscribe(token, label());
            synchronized (Pushes.class) {
                // The phone left while the server was asked: what leave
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
     * Notifications are off on this phone from now on: nothing is shown or
     * sent to the server any more, and the app gives its token back to
     * Firebase, which then has nothing to deliver to. The subscription at
     * the server is the pages' to remove; a server that still has it is
     * told by Firebase that the token is gone, and drops it.
     */
    static void leave(Context context) {
        PushStore store = new PushStore(context);
        boolean had;
        // With the lock of what is kept, and not the one of asking the
        // server: leaving doesn't wait for a request that is under way,
        // and that request keeps nothing once the phone has left.
        synchronized (Pushes.class) {
            had = store.wanted() || store.token() != null;
            store.setWanted(false);
            store.setSubscribed(null);
            store.setToken(null);
        }
        Notes.clear(context);
        // An app that never had notifications on has no token to give back,
        // and Firebase is not asked for anything.
        if (had && available(context)) {
            FirebaseMessaging messaging = FirebaseMessaging.getInstance();
            messaging.setAutoInitEnabled(false);
            // Not waited for: when it fails, the token stays, and gets nothing shown.
            messaging.deleteToken();
        }
    }

    /**
     * The server's code came: it is sent back, as whoever is signed in. The
     * server takes it only from the person and the sign-in that asked for
     * it, so a code someone else had sent to this phone subscribes nothing.
     */
    static void confirm(Context context, PushMessage message) {
        PushStore store = new PushStore(context);
        synchronized (ASKING) {
            String token;
            synchronized (Pushes.class) {
                token = store.token();
                if (!store.wanted() || token == null || message.code.isEmpty()) {
                    return;
                }
            }
            CriaApi api = new CriaApi(Sessions.of(context), Sessions.http());
            if (api.confirm(token, message.code) != CriaApi.Outcome.OK) {
                return;
            }
            synchronized (Pushes.class) {
                // As in subscribe: nothing is kept for a phone that left meanwhile.
                if (!store.wanted() || !token.equals(store.token())) {
                    return;
                }
                store.setSubscribed(token);
            }
            NativePlugin.subscribed();
        }
    }
}
