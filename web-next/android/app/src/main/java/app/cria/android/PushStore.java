package app.cria.android;

import android.content.Context;
import android.content.SharedPreferences;

/** What the app remembers about its pushes: in its own preferences, as the sign-in. */
final class PushStore {

    private final SharedPreferences prefs;

    PushStore(Context context) {
        prefs = context.getApplicationContext().getSharedPreferences("cria.push", Context.MODE_PRIVATE);
    }

    /** Whether the person turned notifications on, on this phone. */
    boolean wanted() {
        return prefs.getBoolean("wanted", false);
    }

    void setWanted(boolean wanted) {
        prefs.edit().putBoolean("wanted", wanted).apply();
    }

    /**
     * What the links of the app's own notifications carry, and nothing
     * else on the phone knows: made once, at random. Another app can send
     * the app a link too, and this tells its links from the app's own.
     */
    String tapKey() {
        // One at a time, whichever store asks: the first push and a tap
        // may ask at once, and must come to the same key.
        synchronized (PushStore.class) {
            return madeOnce();
        }
    }

    private String madeOnce() {
        String key = prefs.getString("tap-key", null);
        if (key == null) {
            byte[] random = new byte[16];
            new java.security.SecureRandom().nextBytes(random);
            key = Pushes.hex(random);
            // Written before it is used: a link that carries it is checked against what is kept.
            prefs.edit().putString("tap-key", key).commit();
        }
        return key;
    }

    /** Whether a link carries what the app's own notifications carry. */
    boolean isTapKey(String key) {
        return key != null && java.security.MessageDigest.isEqual(
            key.getBytes(java.nio.charset.StandardCharsets.UTF_8),
            tapKey().getBytes(java.nio.charset.StandardCharsets.UTF_8)
        );
    }

    /** The registration token Firebase last gave the app, or null. */
    String token() {
        return prefs.getString("token", null);
    }

    void setToken(String token) {
        SharedPreferences.Editor editor = prefs.edit();
        if (token == null) {
            editor.remove("token");
        } else {
            editor.putString("token", token);
        }
        editor.apply();
    }

    /** The token the server has as this app's subscription, or null: the server knows of no other. */
    String subscribed() {
        return prefs.getString("subscribed", null);
    }

    void setSubscribed(String token) {
        SharedPreferences.Editor editor = prefs.edit();
        if (token == null) {
            editor.remove("subscribed");
        } else {
            editor.putString("subscribed", token);
        }
        editor.apply();
    }
}
