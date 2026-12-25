package app.cria.android;

import java.io.IOException;
import okhttp3.Call;
import okhttp3.MediaType;
import okhttp3.OkHttpClient;
import okhttp3.Request;
import okhttp3.RequestBody;
import okhttp3.Response;
import org.json.JSONException;
import org.json.JSONObject;

/**
 * The few requests the app's native part makes to the server itself, for
 * what happens while no page of the app is open: a notification's buttons,
 * and subscribing to pushes. Each goes out as whoever is signed in
 * (Session).
 */
public final class CriaApi {

    /** The most that is read of an answer. */
    private static final long MOST_READ = 64 * 1024;

    /** How a request ended. */
    public enum Outcome {
        OK,
        /** Nobody is signed in, or someone else than the push was for. */
        SIGNED_OUT,
        /** The server said no: the task is gone, or may not be changed. */
        REFUSED,
        /** The server could not be asked, or failed. The same request may work later. */
        FAILED,
    }

    /** For how long Snooze puts a reminder off, in minutes: as in the web app (web-next/src/worker/handlers.ts). */
    public static final int SNOOZE_MINUTES = 60;

    private static final MediaType JSON = MediaType.get("application/json");
    private static final MediaType MERGE_PATCH = MediaType.get("application/merge-patch+json");

    private final Session session;
    private final OkHttpClient http;

    private volatile boolean givenUp;
    private volatile Call sending;

    /**
     * Whoever asked waits no longer: a request that is under way is
     * ended, and none is begun after this. One the server has taken
     * already is done all the same.
     */
    public void giveUp() {
        givenUp = true;
        Call call = sending;
        if (call != null) {
            call.cancel();
        }
    }

    public CriaApi(Session session, OkHttpClient http) {
        this.session = session;
        this.http = http;
    }

    /** What the server answered: its status, and what it said. */
    private static final class Answer {

        final int status;
        final String body;

        Answer(int status, String body) {
            this.status = status;
            this.body = body;
        }
    }

    /** Thrown inside send for a push that is for someone else than whoever is signed in. */
    private static final class NotTheirs extends Exception {}

    /** For `as`: whoever is signed in. Only the app's own requests are made so, never one a push asked for. */
    private static final long ANYONE = -1;

    /**
     * Sends a request as whoever is signed in, who has to be `as`
     * (ANYONE for whoever it is). A push that names nobody (0) is for
     * nobody. A token the server no longer takes is swapped once.
     */
    private Answer send(long as, String method, String path, RequestBody body) throws Session.SignedOut, NotTheirs, IOException {
        Answer answer = null;
        for (int attempt = 0; attempt < 2; attempt++) {
            String server = session.server();
            String access = session.access();
            if (server == null) {
                throw new Session.SignedOut();
            }
            if (as != ANYONE && (as == 0 || Session.personOf(access) != as)) {
                throw new NotTheirs();
            }
            Request request = new Request.Builder()
                .url(server + "/api/v2" + path)
                .header("Authorization", "Bearer " + access)
                .method(method, body)
                .build();
            // Not begun, and ended where it is under way, once the one who
            // asked has given up: what they were told must stay true.
            Call call = http.newCall(request);
            sending = call;
            if (givenUp) {
                call.cancel();
            }
            try (Response response = call.execute()) {
                // No more of it than an answer of the API takes: a server may send anything.
                answer = new Answer(response.code(), response.peekBody(MOST_READ).string());
            }
            if (answer.status != 401) {
                return answer;
            }
            // The token is one the server no longer takes: the next asks anew.
            session.refused(access);
        }
        return answer;
    }

    private Outcome outcomeOf(long as, String method, String path, RequestBody body) {
        try {
            Answer answer = send(as, method, path, body);
            if (answer.status >= 200 && answer.status <= 299) {
                return Outcome.OK;
            }
            // Nothing to change: the task was checked off already.
            if (answer.status == 304) {
                return Outcome.OK;
            }
            if (answer.status == 401) {
                return Outcome.SIGNED_OUT;
            }
            return answer.status >= 400 && answer.status < 500 && answer.status != 429 ? Outcome.REFUSED : Outcome.FAILED;
        } catch (Session.SignedOut | NotTheirs e) {
            return Outcome.SIGNED_OUT;
        } catch (IOException e) {
            return Outcome.FAILED;
        }
    }

    private static RequestBody json(JSONObject object) {
        return RequestBody.create(object.toString(), JSON);
    }

    /** Checks a task off, as the person the push was for. */
    public Outcome done(long task, long as) {
        try {
            return outcomeOf(as, "PATCH", "/tasks/" + task, RequestBody.create(new JSONObject().put("done", true).toString(), MERGE_PATCH));
        } catch (JSONException e) {
            return Outcome.FAILED;
        }
    }

    /** Reminds of a task again, in so many minutes. */
    public Outcome snooze(long task, int minutes, long as) {
        try {
            return outcomeOf(as, "POST", "/tasks/" + task + "/snooze", json(new JSONObject().put("minutes", minutes)));
        } catch (JSONException e) {
            return Outcome.FAILED;
        }
    }

    /** Marks a notification as read in the app's list. */
    public Outcome read(long notification, long as) {
        try {
            return outcomeOf(as, "PUT", "/notifications/" + notification, json(new JSONObject().put("read", true)));
        } catch (JSONException e) {
            return Outcome.FAILED;
        }
    }

    /** How subscribing to pushes went. */
    public enum Subscribing {
        /** The app is subscribed. */
        ON,
        /** The server sent a code to the token, to send back (confirm). */
        CODE_SENT,
        /** The server has no Firebase project, or not the one the app was built for. */
        NOT_SET_UP,
        SIGNED_OUT,
        FAILED,
    }

    /** Tells the server the app's registration token: see pkg/cria/push/fcm.go for what follows. */
    public Subscribing subscribe(String token, String label) {
        try {
            Answer answer = send(ANYONE, "POST", "/push/devices", json(new JSONObject().put("token", token).put("label", label)));
            if (answer.status == 200) {
                return new JSONObject(answer.body).optBoolean("subscribed", false) ? Subscribing.ON : Subscribing.CODE_SENT;
            }
            if (answer.status == 401) {
                return Subscribing.SIGNED_OUT;
            }
            // 503: no Firebase project. 422: Firebase does not know the token for the server's project.
            return answer.status == 503 || answer.status == 422 ? Subscribing.NOT_SET_UP : Subscribing.FAILED;
        } catch (Session.SignedOut | NotTheirs e) {
            return Subscribing.SIGNED_OUT;
        } catch (IOException | JSONException e) {
            return Subscribing.FAILED;
        }
    }

    /** Sends back the code the server sent to the token, as whoever is signed in. */
    public Outcome confirm(String token, String code) {
        try {
            return outcomeOf(ANYONE, "POST", "/push/devices/confirm", json(new JSONObject().put("token", token).put("code", code)));
        } catch (JSONException e) {
            return Outcome.FAILED;
        }
    }
}
