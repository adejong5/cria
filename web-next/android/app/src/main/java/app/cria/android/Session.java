package app.cria.android;

import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.util.Base64;
import java.util.HashMap;
import java.util.Map;
import okhttp3.FormBody;
import okhttp3.HttpUrl;
import okhttp3.OkHttpClient;
import okhttp3.Request;
import okhttp3.Response;
import org.json.JSONException;
import org.json.JSONObject;

/**
 * The sign-in, as the app's native part keeps it.
 *
 * The server gives the app a token that works for a short while, and a
 * second one that gets it the next pair. The server takes each second one
 * once, so one place has to hold it: the pages of the app and a
 * notification's buttons, which work while no page is open, both ask here.
 * One call at a time swaps it (the methods are synchronized, and the app
 * is one process).
 *
 * The token is sent to the server it is a sign-in at, and nowhere else.
 */
public final class Session {

    /** The sign-in is over: there is none, or the server refused to continue it. */
    public static final class SignedOut extends Exception {

        public SignedOut() {
            super("signed out");
        }
    }

    /** The time, for tests to set. */
    public interface Clock {
        long now();
    }

    /** The most that is read of the server's answer. Tokens are a few thousand bytes. */
    private static final long MOST_READ = 64 * 1024;

    /** A token is swapped this long before it stops working, so that a request made with it arrives in time. */
    static final long MARGIN_MS = 60_000;

    private static final String SERVER = "server";
    private static final String REFRESH = "refresh";
    private static final String ACCESS = "access";
    private static final String EXPIRES = "expires";
    /** Whose sign-in it is, once a token said so. */
    private static final String PERSON = "person";

    private final SessionStore store;
    private final OkHttpClient http;
    private final Clock clock;

    public Session(SessionStore store, OkHttpClient http, Clock clock) {
        this.store = store;
        this.http = http;
        this.clock = clock;
    }

    /**
     * A sign-in began: at this server, continued with this token. Whatever
     * was kept before is forgotten. Throws when the phone doesn't keep it.
     */
    public synchronized void begin(String server, String refresh) throws SessionStore.NotKept {
        Map<String, String> values = new HashMap<>();
        values.put(SERVER, server);
        values.put(REFRESH, refresh);
        values.put(ACCESS, null);
        values.put(EXPIRES, null);
        values.put(PERSON, null);
        store.set(values);
    }

    /**
     * Forgets the sign-in, without a word to the server. Throws when the
     * phone's storage fails in every way there is: the running app has
     * none then, and one that starts again finds it.
     */
    public synchronized void end() throws SessionStore.NotKept {
        Map<String, String> values = new HashMap<>();
        values.put(SERVER, null);
        values.put(REFRESH, null);
        values.put(ACCESS, null);
        values.put(EXPIRES, null);
        values.put(PERSON, null);
        try {
            store.set(values);
        } catch (SessionStore.NotKept e) {
            // A sign-in that was ended may not come back when the app
            // starts again: it goes by whatever means are left.
            store.wipe();
        }
    }

    /** Whether a server's address is one a request can go to: http or https, as the pages keep it. */
    public static boolean isAddress(String server) {
        return server != null && HttpUrl.parse(server) != null;
    }

    /** A token, and the server it is for. */
    public static final class Granted {

        public final String server;
        public final String access;

        Granted(String server, String access) {
            this.server = server;
            this.access = access;
        }
    }

    /**
     * A token for a request, with the server it is for, read as one: a
     * sign-in that ends and another that begins in between never has its
     * token sent to the server of the one before.
     */
    public synchronized Granted granted() throws SignedOut, IOException {
        String access = access();
        String server = server();
        if (server == null) {
            throw new SignedOut();
        }
        return new Granted(server, access);
    }

    /** The server the sign-in is at, or null without one. */
    public synchronized String server() {
        return store.get(REFRESH) == null ? null : store.get(SERVER);
    }

    /**
     * A token for the sign-in at this server, as the pages ask for one. A
     * sign-in kept for another server is not this one's to see: it is
     * forgotten, and there is none.
     */
    public synchronized String access(String server) throws SignedOut, IOException {
        String kept = server();
        if (kept != null && !kept.equals(server)) {
            end();
            throw new SignedOut();
        }
        return access();
    }

    /**
     * Who is signed in: the person's number, or 0 when nobody is, or when
     * that can't be found out now. Known from the first token on, and kept:
     * a notification is shown to its person also while the server can't be
     * reached. Before that the server is asked for a token: not for the
     * main thread.
     */
    public long person() {
        synchronized (this) {
            if (store.get(REFRESH) == null) {
                return 0;
            }
            String kept = store.get(PERSON);
            if (kept != null) {
                try {
                    return Long.parseLong(kept);
                } catch (NumberFormatException e) {
                    // Asked for below.
                }
            }
        }
        try {
            return personOf(access());
        } catch (SignedOut | IOException e) {
            return 0;
        }
    }

    /**
     * The server refused a request made with this token: it is not handed
     * out again. The next call asks the server, which says whether the
     * sign-in is over.
     */
    public synchronized void refused(String access) {
        if (access != null && access.equals(store.get(ACCESS))) {
            Map<String, String> values = new HashMap<>();
            values.put(ACCESS, null);
            values.put(EXPIRES, null);
            try {
                store.set(values);
            } catch (SessionStore.NotKept e) {
                // The running app has it no more, which is what counts here.
            }
        }
    }

    /**
     * A token for a request to the server. Swapped for a new one first when
     * it is about to stop working. Throws SignedOut when there is no
     * sign-in or the server ends it, and IOException when the server
     * can't be asked: the sign-in stays as it is then, to try again. The
     * IOException is a SessionStore.NotKept when the server gave a token
     * that the phone then failed to write. The running app goes on with
     * it; one that starts again finds the token before it, which the
     * server has used up, and is signed out.
     */
    public synchronized String access() throws SignedOut, IOException {
        String server = store.get(SERVER);
        String refresh = store.get(REFRESH);
        if (server == null || refresh == null) {
            throw new SignedOut();
        }
        String access = store.get(ACCESS);
        if (access != null && expires() - MARGIN_MS > clock.now()) {
            return access;
        }
        return keep(swap(server, refresh));
    }

    /** Forgets a sign-in that continues nothing any more. When that fails it stays, and is found to be none again the next time. */
    private void forget() {
        try {
            end();
        } catch (SessionStore.NotKept e) {
            // As said above.
        }
    }

    /**
     * Swaps what continues the sign-in for a new token at the server, and
     * gives the server's answer. A refusal ends the sign-in; anything else
     * that goes wrong leaves it as it is.
     */
    private JSONObject swap(String server, String refresh) throws SignedOut, IOException {
        HttpUrl address = HttpUrl.parse(server + "/api/v2/oauth/token");
        if (address == null) {
            // Not an address a request can go to: no sign-in is to be had there.
            forget();
            throw new SignedOut();
        }
        Request request = new Request.Builder()
            .url(address)
            .post(new FormBody.Builder().add("grant_type", "refresh_token").add("refresh_token", refresh).build())
            .build();
        int status;
        String said;
        try (Response response = http.newCall(request).execute()) {
            status = response.code();
            // Only an answer with tokens is read, and no more of it than
            // tokens take: a server may send anything, of any length.
            said = status == 200 ? response.peekBody(MOST_READ).string() : "";
        }
        if (status >= 400 && status < 500 && status != 429) {
            // Refused: it continues nothing any more, and is not kept.
            forget();
            throw new SignedOut();
        }
        if (status != 200) {
            throw new IOException("The server answered " + status);
        }
        try {
            return new JSONObject(said);
        } catch (JSONException e) {
            throw new IOException("The server's answer could not be read");
        }
    }

    /** Keeps the tokens of the server's answer, and gives the one for requests. */
    private String keep(JSONObject answer) throws IOException {
        String next = answer.optString("access_token", "");
        String nextRefresh = answer.optString("refresh_token", "");
        long lasts = answer.optLong("expires_in", 0);
        if (next.isEmpty()) {
            throw new IOException("The server sent no token");
        }
        Map<String, String> values = new HashMap<>();
        values.put(ACCESS, next);
        long person = personOf(next);
        if (person != 0) {
            values.put(PERSON, Long.toString(person));
        }
        values.put(EXPIRES, Long.toString(lasts > 0 ? clock.now() + lasts * 1000 : expiryOf(next)));
        if (!nextRefresh.isEmpty()) {
            // The only one the server takes next.
            values.put(REFRESH, nextRefresh);
        }
        store.set(values);
        return next;
    }

    private long expires() {
        try {
            return Long.parseLong(store.get(EXPIRES));
        } catch (NumberFormatException e) {
            return 0;
        }
    }

    /**
     * When a token runs out, as the server wrote it into the token, in
     * milliseconds: for an answer that doesn't say how long its token
     * lasts. 0 when that can't be read: such a token is used once, and the
     * next call asks for another.
     */
    private static long expiryOf(String access) {
        JSONObject claims = claims(access);
        return claims == null ? 0 : claims.optLong("exp", 0) * 1000;
    }

    /** What the server wrote into a token, or null when it can't be read. The server is the one that checks a token. */
    private static JSONObject claims(String access) {
        try {
            String[] parts = access.split("\\.");
            if (parts.length != 3) {
                return null;
            }
            return new JSONObject(new String(Base64.getUrlDecoder().decode(parts[1]), StandardCharsets.UTF_8));
        } catch (IllegalArgumentException | JSONException e) {
            return null;
        }
    }

    /**
     * Whose token it is: the person's number, or 0 when it can't be read.
     * Read to tell whether a notification is for whoever is signed in.
     */
    public static long personOf(String access) {
        JSONObject claims = claims(access);
        return claims == null ? 0 : claims.optLong("id", 0);
    }
}
