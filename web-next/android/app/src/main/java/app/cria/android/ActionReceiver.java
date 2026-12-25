package app.cria.android;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.TimeoutException;

/**
 * A notification's Done or Snooze was pressed: it is done here, without
 * opening the app, as whoever is signed in, if that is the person the push
 * was for. Not exported: only the app's own notifications reach it.
 */
public class ActionReceiver extends BroadcastReceiver {

    /** Android gives a receiver ten seconds. */
    private static final long BUDGET_SECONDS = 9;

    private static final ExecutorService WORK = Executors.newCachedThreadPool();

    @Override
    public void onReceive(Context context, Intent intent) {
        String button = intent.getStringExtra(Notes.EXTRA_BUTTON);
        String json = intent.getStringExtra(Notes.EXTRA_MESSAGE);
        PushMessage message = PushMessage.read(json);
        if (message.taskId == 0 || message.userId == 0 || !message.buttons.contains(button)) {
            return;
        }
        Context app = context.getApplicationContext();
        PendingResult pending = goAsync();
        Future<CriaApi.Outcome> asked = WORK.submit(() -> press(app, message, button));
        WORK.execute(() -> {
            CriaApi.Outcome outcome;
            try {
                outcome = asked.get(BUDGET_SECONDS, TimeUnit.SECONDS);
            } catch (TimeoutException | InterruptedException | ExecutionException e) {
                asked.cancel(true);
                outcome = CriaApi.Outcome.FAILED;
            }
            if (outcome == CriaApi.Outcome.OK) {
                Notes.dismiss(app, message);
                NativePlugin.changed(message.taskId);
                // Dealt with: it isn't unread in the list any more. After
                // the answer, and not part of it: when this is slow or
                // fails, the notification only stays marked unread.
                if (message.notificationId != 0) {
                    WORK.execute(() -> new CriaApi(Sessions.of(app), Sessions.http()).read(message.notificationId, message.userId));
                }
            } else {
                Notes.showFailure(app, message, button, outcome);
            }
            pending.finish();
        });
    }

    private static CriaApi.Outcome press(Context app, PushMessage message, String button) {
        CriaApi api = new CriaApi(Sessions.of(app), Sessions.http());
        return PushMessage.DONE.equals(button)
            ? api.done(message.taskId, message.userId)
            : api.snooze(message.taskId, CriaApi.SNOOZE_MINUTES, message.userId);
    }
}
