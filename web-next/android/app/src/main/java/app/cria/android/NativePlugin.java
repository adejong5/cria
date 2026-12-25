package app.cria.android;

import com.getcapacitor.JSObject;
import com.getcapacitor.Plugin;
import com.getcapacitor.PluginCall;
import com.getcapacitor.PluginMethod;
import com.getcapacitor.annotation.CapacitorPlugin;
import java.io.IOException;
import org.json.JSONObject;

/**
 * What the app's pages ask its native part for (web-next/src/app/native.ts):
 * the sign-in, which is kept here. See Session.
 *
 * Capacitor runs these off the main thread, one at a time.
 */
@CapacitorPlugin(name = "CriaNative")
public class NativePlugin extends Plugin {

    private Session session() {
        return Sessions.of(getContext());
    }

    /** A sign-in began at the server, continued with this token. */
    @PluginMethod
    public void begin(PluginCall call) {
        String server = call.getString("server");
        String refresh = call.getString("refresh");
        if (server == null || server.isEmpty() || refresh == null || refresh.isEmpty()) {
            call.reject("A sign-in has a server and a token.");
            return;
        }
        try {
            session().begin(server, refresh);
        } catch (SessionStore.NotKept e) {
            call.reject("The sign-in could not be kept on this phone.");
            return;
        }
        call.resolve();
    }

    /** Forgets the sign-in. */
    @PluginMethod
    public void end(PluginCall call) {
        try {
            session().end();
        } catch (SessionStore.NotKept e) {
            call.reject("The sign-in could not be removed from this phone.");
            return;
        }
        call.resolve();
    }

    /**
     * A token for the sign-in at the server: null when none is kept for that
     * server, or the server ended it. Rejected when the server can't be asked.
     */
    @PluginMethod
    public void token(PluginCall call) {
        String server = call.getString("server");
        if (server == null || server.isEmpty()) {
            call.reject("A token is asked for a server.");
            return;
        }
        JSObject answer = new JSObject();
        try {
            answer.put("token", session().access(server));
        } catch (Session.SignedOut e) {
            // None is kept for this server, or the server ended it.
            answer.put("token", JSONObject.NULL);
        } catch (SessionStore.NotKept e) {
            call.reject("The sign-in could not be kept on this phone.");
            return;
        } catch (IOException e) {
            // Without the reason: an error's words can hold an address.
            call.reject("The server can't be reached.");
            return;
        }
        call.resolve(answer);
    }
}
