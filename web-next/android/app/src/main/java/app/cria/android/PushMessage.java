package app.cria.android;

import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

/**
 * A push, as the server writes it (pkg/cria/push), read as the web app's
 * service worker reads it (web-next/src/worker/message.ts): the two show
 * the same notification for the same push.
 */
public final class PushMessage {

    /** The type of the message that carries a code, to show that a token is the app's own. Never shown. */
    public static final String CONFIRM = "cria.confirm";
    /** The type of a test push. */
    public static final String TEST = "cria.test";

    /** The buttons a notification can have. */
    public static final String DONE = "done";
    public static final String SNOOZE = "snooze";

    /** The notification's name, like "task.reminder". */
    public final String type;
    public final String title;
    /** Empty for none. */
    public final String body;
    /** 0 for none, as the three below. */
    public final long taskId;
    public final long notificationId;
    /** Who the push is for: nothing is done from it for anyone else. */
    public final long userId;
    /** The buttons to show, of DONE and SNOOZE, and only for a push about a task. */
    public final List<String> buttons;
    /** The code of a CONFIRM message. Empty in any other. */
    public final String code;

    private PushMessage(String type, String title, String body, long taskId, long notificationId, long userId, List<String> buttons, String code) {
        this.type = type;
        this.title = title;
        this.body = body;
        this.taskId = taskId;
        this.notificationId = notificationId;
        this.userId = userId;
        this.buttons = Collections.unmodifiableList(buttons);
        this.code = code;
    }

    /**
     * Reads a push. What isn't a message of the server's still reads, as a
     * plain note that says there is something new.
     */
    public static PushMessage read(String json) {
        JSONObject from;
        try {
            from = new JSONObject(json == null ? "" : json);
        } catch (JSONException e) {
            from = new JSONObject();
        }
        String title = text(from, "title");
        String body = text(from, "body");
        long taskId = id(from, "task_id");
        List<String> buttons = new ArrayList<>();
        JSONArray actions = from.optJSONArray("actions");
        // Buttons act on a task: without one there is nothing to press them for.
        if (actions != null && taskId != 0) {
            for (int i = 0; i < actions.length(); i++) {
                Object action = actions.opt(i);
                if ((DONE.equals(action) || SNOOZE.equals(action)) && !buttons.contains(action)) {
                    buttons.add((String) action);
                }
            }
        }
        return new PushMessage(
            text(from, "type"),
            title.isEmpty() ? "Cria" : title,
            body.isEmpty() && title.isEmpty() ? "You have a new notification." : body,
            taskId,
            id(from, "notification_id"),
            id(from, "user_id"),
            buttons,
            text(from, "code")
        );
    }

    private static String text(JSONObject from, String name) {
        Object value = from.opt(name);
        return value instanceof String ? ((String) value).trim() : "";
    }

    /** An id as the server gives one, or 0 for anything else. */
    private static long id(JSONObject from, String name) {
        Object value = from.opt(name);
        if (value instanceof Integer || value instanceof Long) {
            long id = ((Number) value).longValue();
            return id > 0 ? id : 0;
        }
        return 0;
    }

    /** What a later notification takes the place of an earlier one by. */
    public String tag() {
        return notificationId != 0 ? "cria:" + notificationId : "cria:" + type + ":" + (taskId != 0 ? Long.toString(taskId) : "");
    }

    /** Where tapping the notification leads, in the app. */
    public String path() {
        if (taskId != 0) {
            return "/tasks/" + taskId;
        }
        return TEST.equals(type) ? "/settings/notifications" : "/notifications";
    }

    /** Whether it is the kind that wakes the phone: a reminder. */
    public boolean urgent() {
        return "task.reminder".equals(type);
    }
}
