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
