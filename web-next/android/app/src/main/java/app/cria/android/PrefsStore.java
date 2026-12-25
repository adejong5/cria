package app.cria.android;

import android.content.Context;
import android.content.SharedPreferences;
import java.util.Map;

/**
 * The sign-in, in the app's own preferences: a file only the app can read,
 * and that is in no backup (the manifest's allowBackup and
 * data_extraction_rules.xml).
 */
final class PrefsStore implements SessionStore {

    private static final String FILE = "cria.session";

    private final Context context;
    private final SharedPreferences prefs;

    PrefsStore(Context context) {
        this.context = context.getApplicationContext();
        prefs = this.context.getSharedPreferences(FILE, Context.MODE_PRIVATE);
    }

    @Override
    public void wipe() throws NotKept {
        // Emptied, and where even that can't be written, the file itself
        // is removed: that needs no room on the phone's storage.
        if (!prefs.edit().clear().commit() && !context.deleteSharedPreferences(FILE)) {
            throw new NotKept();
        }
    }

    @Override
    public String get(String name) {
        return prefs.getString(name, null);
    }

    @Override
    public void set(Map<String, String> values) throws NotKept {
        SharedPreferences.Editor editor = prefs.edit();
        for (Map.Entry<String, String> value : values.entrySet()) {
            if (value.getValue() == null) {
                editor.remove(value.getKey());
            } else {
                editor.putString(value.getKey(), value.getValue());
            }
        }
        // Written before the call returns: the token the server just gave
        // is the only one it will take next. A write that failed is said,
        // or the sign-in would end at the next swap with no trace of why.
        if (!editor.commit()) {
            throw new NotKept();
        }
    }
}
