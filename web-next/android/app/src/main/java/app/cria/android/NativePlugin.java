package app.cria.android;

import android.util.Log;
import com.getcapacitor.JSObject;
import com.getcapacitor.Plugin;
import com.getcapacitor.PluginCall;
import com.getcapacitor.PluginMethod;
import com.getcapacitor.annotation.CapacitorPlugin;
import java.io.IOException;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import org.json.JSONObject;

/**
 * What the app's pages ask its native part for (web-next/src/app/native.ts):
 * the sign-in, which is kept here. See Session.
 *
 * Capacitor runs these off the main thread, one at a time.
 */
@CapacitorPlugin(name = "CriaNative")
public class NativePlugin extends Plugin {

    // Why a call is rejected, for the pages to tell apart (web-next/src/app/native.ts).
    private static final String BAD_CALL = "bad-call";
    private static final String NOT_KEPT = "not-kept";
    private static final String UNREACHABLE = "unreachable";
    private static final String FAILED = "failed";

    /**
     * Where every call about the sign-in runs: off Capacitor's one thread
     * for all plugins, since asking for a token may wait for the server,
     * and one at a time in the order the pages made them, so that a token
     * asked for before a new sign-in began is answered before it begins.
     */
    private static final ExecutorService WORK = Executors.newSingleThreadExecutor();

    private Session session() {
        return Sessions.of(getContext());
    }

    /** A sign-in began at the server, continued with this token. */
    @PluginMethod
    public void begin(PluginCall call) {
        String server = call.getString("server");
        String refresh = call.getString("refresh");
        if (!Session.isAddress(server) || refresh == null || refresh.isEmpty()) {
            call.reject("A sign-in has a server and a token.", BAD_CALL);
            return;
        }
        Session session = session();
        answered(call, "The sign-in could not be kept on this phone.", () -> {
            session.begin(server, refresh);
            return null;
        });
    }

    /** Forgets the sign-in. */
    @PluginMethod
    public void end(PluginCall call) {
        Session session = session();
        answered(call, "The sign-in could not be removed from this phone.", () -> {
            session.end();
            return null;
        });
    }

    /**
     * A token for the sign-in at the server: null when none is kept for that
     * server, or the server ended it. Rejected when the server can't be asked.
     */
    @PluginMethod
    public void token(PluginCall call) {
        String server = call.getString("server");
        // Anything else would count as another server, and end the sign-in that is kept.
        if (!Session.isAddress(server)) {
            call.reject("A token is asked for a server.", BAD_CALL);
            return;
        }
        Session session = session();
        answered(call, "The sign-in could not be kept on this phone.", () -> {
            JSObject answer = new JSObject();
            try {
                answer.put("token", session.access(server));
            } catch (Session.SignedOut e) {
                // None is kept for this server, or the server ended it.
                answer.put("token", JSONObject.NULL);
            }
            return answer;
        });
    }

    /** What a call does, on WORK: it gives the answer, or null for none. */
    private interface Doing {
        JSObject run() throws IOException;
    }

    /**
     * Does it on WORK and answers the call, whatever happens: a call left
     * unanswered has the page wait for good.
     */
    private static void answered(PluginCall call, String notKept, Doing doing) {
        WORK.execute(() -> {
            JSObject answer;
            try {
                answer = doing.run();
            } catch (SessionStore.NotKept e) {
                call.reject(notKept, NOT_KEPT);
                return;
            } catch (IOException e) {
                // Without the reason: an error's words can hold an address.
                call.reject("The server can't be reached.", UNREACHABLE);
                return;
            } catch (RuntimeException e) {
                // Its kind is logged and its words are not: they can hold an address.
                Log.e("Cria", "A call about the sign-in failed: " + e.getClass().getName());
                call.reject("The sign-in could not be asked about.", FAILED);
                return;
            }
            if (answer == null) {
                call.resolve();
            } else {
                call.resolve(answer);
            }
        });
    }
}
