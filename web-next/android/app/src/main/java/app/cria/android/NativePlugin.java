package app.cria.android;

import android.Manifest;
import android.app.NotificationManager;
import android.content.Context;
import android.os.Build;
import android.util.Log;
import com.getcapacitor.JSObject;
import com.getcapacitor.PermissionState;
import com.getcapacitor.Plugin;
import com.getcapacitor.PluginCall;
import com.getcapacitor.PluginMethod;
import com.getcapacitor.annotation.CapacitorPlugin;
import com.getcapacitor.annotation.Permission;
import com.getcapacitor.annotation.PermissionCallback;
import com.google.android.gms.tasks.Tasks;
import com.google.firebase.messaging.FirebaseMessaging;
import java.io.IOException;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.TimeoutException;
import org.json.JSONObject;

/**
 * What the app's pages ask its native part for (web-next/src/app/native.ts):
 * the sign-in, which is kept here. See Session.
 *
 * Capacitor runs these off the main thread, one at a time.
 */
@CapacitorPlugin(
    name = "CriaNative",
    permissions = { @Permission(alias = NativePlugin.NOTIFICATIONS, strings = { Manifest.permission.POST_NOTIFICATIONS }) }
)
public class NativePlugin extends Plugin {

    static final String NOTIFICATIONS = "notifications";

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

    /** Where turning notifications on runs, one at a time. */
    private static final ExecutorService PUSH_WORK = Executors.newSingleThreadExecutor();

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
        Context context = getContext();
        answered(call, "The sign-in could not be removed from this phone.", () -> {
            try {
                session.end();
            } finally {
                // The next person to sign in is asked for themselves, and
                // sees nothing of this one's, whether or not the phone
                // forgot the sign-in.
                Pushes.leave(context);
            }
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

    // Notifications. See Pushes and MessagingService.

    /** Whether Android lets the app show notifications: "granted", "denied", or "prompt" when the person is yet to be asked. */
    private String permission() {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU) {
            // Before Android 13 an app may, until the person turns it off in the settings.
            return getContext().getSystemService(NotificationManager.class).areNotificationsEnabled() ? "granted" : "denied";
        }
        switch (getPermissionState(NOTIFICATIONS)) {
            case GRANTED:
                return "granted";
            case DENIED:
                return "denied";
            default:
                return "prompt";
        }
    }

    private JSObject currentPushState() {
        String token = Pushes.steps(getContext()).on();
        JSObject state = new JSObject();
        state.put("available", Pushes.available(getContext()));
        String project = Pushes.project(getContext());
        state.put("project", project == null ? JSONObject.NULL : project);
        state.put("permission", permission());
        state.put("on", token != null);
        // What the server lists this app's subscription by.
        state.put("endpoint", token != null ? Pushes.shownAs(token) : JSONObject.NULL);
        return state;
    }

    /** How notifications stand on this phone. */
    @PluginMethod
    public void pushState(PluginCall call) {
        call.resolve(currentPushState());
    }

    /**
     * Turns notifications on, on this phone: asks the person for Android's
     * permission where it takes one, gets the app's registration token
     * from Firebase, and tells the server. Resolves with the state, and
     * with `asked`: what the server said ("on", "code-sent", "not-set-up",
     * "signed-out", "failed"), or nothing when it wasn't asked.
     */
    @PluginMethod
    public void pushOn(PluginCall call) {
        if (!Pushes.available(getContext())) {
            call.resolve(currentPushState());
            return;
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU && getPermissionState(NOTIFICATIONS) != PermissionState.GRANTED) {
            requestPermissionForAlias(NOTIFICATIONS, call, "pushAllowed");
            return;
        }
        // Before Android 13 nobody is asked: the person turned the app's
        // notifications off in Android's settings, and nothing is turned
        // on here that Android would not show.
        if (!"granted".equals(permission())) {
            call.resolve(currentPushState());
            return;
        }
        turnOn(call);
    }

    @PermissionCallback
    private void pushAllowed(PluginCall call) {
        if (getPermissionState(NOTIFICATIONS) == PermissionState.GRANTED) {
            turnOn(call);
        } else {
            call.resolve(currentPushState());
        }
    }

    private void turnOn(PluginCall call) {
        Context context = getContext();
        // On a thread of its own: it waits for Firebase and for the server,
        // and neither Capacitor's thread for all plugins nor the sign-in's
        // (WORK, which every request of the pages asks for a token) waits
        // with it.
        PUSH_WORK.execute(() -> {
            // Wanted from here on, for the code the server sends to be
            // answered; and as it was before, if this comes to nothing.
            PushSteps steps = Pushes.steps(context);
            boolean before = steps.want();
            String asked;
            try {
                Notes.channels(context);
                FirebaseMessaging messaging = FirebaseMessaging.getInstance();
                messaging.setAutoInitEnabled(true);
                String token = Tasks.await(messaging.getToken(), 15, TimeUnit.SECONDS);
                asked = saidBy(steps.subscribe(token));
            } catch (ExecutionException | TimeoutException e) {
                // Firebase gave no token: no Google services on the phone, or no connection.
                asked = "failed";
            } catch (InterruptedException e) {
                // Whoever interrupted the thread still finds it interrupted.
                Thread.currentThread().interrupt();
                asked = "failed";
            } catch (RuntimeException e) {
                // Whatever else went wrong: the page still gets its answer.
                asked = "failed";
            }
            try {
                if (!before && !"on".equals(asked) && !"code-sent".equals(asked)) {
                    // Not turned on after all: nothing is shown, and a new
                    // token is not sent to the server behind the person's back.
                    Pushes.leave(context);
                }
                JSObject state = currentPushState();
                state.put("asked", asked);
                call.resolve(state);
            } catch (RuntimeException e) {
                call.reject("Notifications couldn't be turned on.", FAILED);
            }
        });
    }

    private static String saidBy(CriaApi.Subscribing how) {
        switch (how) {
            case ON:
                return "on";
            case CODE_SENT:
                return "code-sent";
            case NOT_SET_UP:
                return "not-set-up";
            case SIGNED_OUT:
                return "signed-out";
            default:
                return "failed";
        }
    }

    /**
     * Turns notifications off, on this phone: a new token is not sent to
     * the server any more, and what is showing is taken down. The
     * subscription at the server is the page's to remove.
     */
    @PluginMethod
    public void pushOff(PluginCall call) {
        Context context = getContext();
        Pushes.leave(context);
        call.resolve(currentPushState());
    }

    /**
     * Whether a link the app was opened with is one of its own
     * notifications': it carries the key they carry. Any app on the phone
     * can open the app with a link; only for its own does the app do more
     * than show a page.
     */
    @PluginMethod
    public void pushTapped(PluginCall call) {
        JSObject answer = new JSObject();
        answer.put("ours", new PushStore(getContext()).isTapKey(call.getString("key")));
        call.resolve(answer);
    }

    /** Takes down the notifications that are showing: they were for whoever was signed in before. */
    @PluginMethod
    public void pushClear(PluginCall call) {
        Notes.clear(getContext());
        call.resolve();
    }

    // What happens outside the pages is told to them while they are open,
    // as the web app's service worker tells its pages: listeners of "news".

    private static volatile NativePlugin open;

    @Override
    public void load() {
        open = this;
    }

    @Override
    protected void handleOnDestroy() {
        if (open == this) {
            open = null;
        }
    }

    /**
     * Tells the pages, when the app is open, that something changed
     * outside them: a push came in (task 0), or a task was checked off or
     * snoozed from a notification.
     */
    static void changed(long task) {
        JSObject news = new JSObject();
        news.put("type", "cria.changed");
        if (task != 0) {
            news.put("task", task);
        }
        tell(news);
    }

    /**
     * Tells the pages that the server has this app's subscription now: the
     * code it sent was sent back. The page that turned notifications on
     * waits for this (src/app/push.ts).
     */
    static void subscribed() {
        JSObject news = new JSObject();
        news.put("type", "cria.subscribed");
        tell(news);
    }

    private static void tell(JSObject news) {
        NativePlugin plugin = open;
        if (plugin != null) {
            plugin.notifyListeners("news", news);
        }
    }
}
