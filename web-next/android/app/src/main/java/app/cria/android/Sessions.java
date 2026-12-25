package app.cria.android;

import android.content.Context;
import java.util.concurrent.TimeUnit;
import okhttp3.OkHttpClient;

/** The one Session of the app, for its pages and for what runs without them. */
final class Sessions {

    private static Session session;
    private static OkHttpClient http;

    private Sessions() {}

    /** How the native part asks the server: with short waits, since a notification's button has ten seconds in all. */
    static synchronized OkHttpClient http() {
        if (http == null) {
            http = new OkHttpClient.Builder()
                .connectTimeout(8, TimeUnit.SECONDS)
                .readTimeout(8, TimeUnit.SECONDS)
                .writeTimeout(8, TimeUnit.SECONDS)
                .callTimeout(9, TimeUnit.SECONDS)
                // A server that sends the app elsewhere is not followed there with what the app holds.
                .followRedirects(false)
                .followSslRedirects(false)
                .build();
        }
        return http;
    }

    static synchronized Session of(Context context) {
        if (session == null) {
            session = new Session(new PrefsStore(context), http(), System::currentTimeMillis);
        }
        return session;
    }
}
