package app.cria.android;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.content.Context;
import android.content.Intent;
import android.net.Uri;
import android.os.Build;

/**
 * The notifications the app shows, drawn from a push by the app itself:
 * with their buttons, and also while no page of the app is open. They are
 * what the web app's service worker shows for the same push
 * (web-next/src/worker/).
 */
final class Notes {

    /** Reminders: they make a sound and show on top. */
    private static final String REMINDERS = "reminders";
    /** Everything else: comments, assignments, what is overdue. */
    private static final String ACTIVITY = "activity";

    static final String EXTRA_MESSAGE = "app.cria.android.message";
    static final String EXTRA_BUTTON = "app.cria.android.button";

    private Notes() {}

    /** The two kinds a person can set up for themselves in Android's settings. Making one that is there changes nothing. */
    static void channels(Context context) {
        NotificationManager manager = context.getSystemService(NotificationManager.class);
        manager.createNotificationChannel(new NotificationChannel(REMINDERS, "Reminders", NotificationManager.IMPORTANCE_HIGH));
        manager.createNotificationChannel(new NotificationChannel(ACTIVITY, "Other notifications", NotificationManager.IMPORTANCE_DEFAULT));
    }

    /**
     * The link that opens a page of the app: the app's own scheme, which
     * the pages read (web-next/src/app/push.ts, `openedBy`). It is sent to
     * the app's own activity by name; no other app is offered it.
     */
    static Uri linkTo(String path, long notification, String key) {
        Uri.Builder link = new Uri.Builder()
            .scheme("vikunja-cria")
            .authority("open")
            .appendQueryParameter("path", path)
            // Says that the link is a notification's of this app (PushStore.tapKey).
            .appendQueryParameter("key", key);
        if (notification != 0) {
            link.appendQueryParameter("notification", Long.toString(notification));
        }
        // The pages follow one link once: two taps are two links.
        return link.appendQueryParameter("at", Long.toString(System.currentTimeMillis())).build();
    }

    private static PendingIntent opens(Context context, String tag, String path, long notification) {
        Intent open = new Intent(Intent.ACTION_VIEW, linkTo(path, notification, new PushStore(context).tapKey()), context, MainActivity.class)
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_SINGLE_TOP);
        return PendingIntent.getActivity(context, tag.hashCode(), open, PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE);
    }

    private static PendingIntent presses(Context context, String tag, String button, String json) {
        Intent press = new Intent(context, ActionReceiver.class)
            // Told apart by the data, so that each notification's buttons are its own.
            .setData(new Uri.Builder().scheme("cria").authority(button).appendPath(tag).build())
            .putExtra(EXTRA_BUTTON, button)
            .putExtra(EXTRA_MESSAGE, json);
        return PendingIntent.getBroadcast(context, 0, press, PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE);
    }

    /** Shows a push. `json` is the message as it came, for the buttons to read again. */
    static void show(Context context, PushMessage message, String json) {
        channels(context);
        Notification.Builder note = new Notification.Builder(context, message.urgent() ? REMINDERS : ACTIVITY)
            .setSmallIcon(R.drawable.ic_stat_cria)
            .setColor(context.getColor(R.color.brand))
            .setContentTitle(message.title)
            .setContentIntent(opens(context, message.tag(), message.path(), message.notificationId))
            .setAutoCancel(true)
            .setShowWhen(true);
        if (!message.body.isEmpty()) {
            note.setContentText(message.body).setStyle(new Notification.BigTextStyle().bigText(message.body));
        }
        for (String button : message.buttons) {
            String says = PushMessage.DONE.equals(button) ? "Done" : "Snooze";
            Notification.Action.Builder action = new Notification.Action.Builder(null, says, presses(context, message.tag(), button, json));
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                // Not from a locked phone: the buttons change the person's
                // tasks, and whoever holds the phone is asked to unlock it.
                action.setAuthenticationRequired(true);
            }
            note.addAction(action.build());
        }
        context.getSystemService(NotificationManager.class).notify(message.tag(), 0, note.build());
    }

    /** Takes every notification of the app's away. */
    static void clear(Context context) {
        context.getSystemService(NotificationManager.class).cancelAll();
    }

    /** Takes a notification away: what it was about is dealt with. */
    static void dismiss(Context context, PushMessage message) {
        context.getSystemService(NotificationManager.class).cancel(message.tag(), 0);
    }

    /**
     * Says that a button's request didn't go through, in the place of the
     * notification it was pressed on. Without buttons: the same request
     * would end the same way. `unsure` when the app stopped waiting for
     * the answer: the server may have done it all the same, and the
     * notice says so. Tapping it opens the task, or the app.
     */
    static void showFailure(Context context, PushMessage message, String button, CriaApi.Outcome outcome, boolean unsure) {
        channels(context);
        String what = PushMessage.DONE.equals(button) ? "checked off" : "snoozed";
        String why;
        String path = "/";
        if (unsure) {
            why = "Cria took too long to answer. Tap to open the task and see.";
            path = message.path();
        } else switch (outcome) {
            case SIGNED_OUT:
                why = "You are signed out of Cria on this phone, or someone else is signed in. Tap to open Cria.";
                break;
            case REFUSED:
                why = "The task is gone, or you may not change it. Tap to open Cria.";
                break;
            default:
                why = "Cria couldn't be reached. Tap to open the task.";
                path = message.path();
        }
        Notification.Builder note = new Notification.Builder(context, ACTIVITY)
            .setSmallIcon(R.drawable.ic_stat_cria)
            .setColor(context.getColor(R.color.brand))
            .setContentTitle((unsure ? "May not be " : "Not ") + what + ": " + message.title)
            .setContentText(why)
            .setStyle(new Notification.BigTextStyle().bigText(why))
            .setContentIntent(opens(context, message.tag(), path, 0))
            .setAutoCancel(true);
        context.getSystemService(NotificationManager.class).notify(message.tag(), 0, note.build());
    }
}
