package app.cria.android;

import android.app.KeyguardManager;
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
        // Not from a locked phone: the buttons change the person's tasks.
        // From Android 12 on, Android itself asks for the phone to be
        // unlocked first (Notes); before that it would let the press
        // through, so it is left undone here, and the notification stays
        // for when the phone is unlocked.
        KeyguardManager keyguard = app.getSystemService(KeyguardManager.class);
        if (keyguard != null && keyguard.isDeviceLocked()) {
            return;
        }
        PendingResult pending = goAsync();
        CriaApi api = new CriaApi(Sessions.of(app), Sessions.http());
        Future<CriaApi.Outcome> asked = WORK.submit(() -> press(api, message, button));
        WORK.execute(() -> {
            try {
                answer(app, api, asked, message, button);
            } finally {
                // Whatever happened: Android is told that the receiver is done.
                pending.finish();
            }
        });
    }

    /**
     * Waited for no longer: the request is ended, and none is begun any
     * more, so that what the person is told next stays true as far as
     * the app can make it.
     */
    private static CriaApi.Outcome givenUp(CriaApi api, Future<CriaApi.Outcome> asked) {
        api.giveUp();
        asked.cancel(true);
        return CriaApi.Outcome.FAILED;
    }

    private static void answer(Context app, CriaApi api, Future<CriaApi.Outcome> asked, PushMessage message, String button) {
        long until = System.nanoTime() + TimeUnit.SECONDS.toNanos(BUDGET_SECONDS);
        CriaApi.Outcome outcome;
        // Given up on: the server may have taken the request all the same
        // (CriaApi.giveUp), so the person is not told that it failed.
        boolean unsure = false;
        try {
            outcome = asked.get(BUDGET_SECONDS, TimeUnit.SECONDS);
        } catch (InterruptedException e) {
            // Whoever interrupted still finds the thread interrupted.
            Thread.currentThread().interrupt();
            outcome = givenUp(api, asked);
            unsure = true;
        } catch (TimeoutException e) {
            outcome = givenUp(api, asked);
            unsure = true;
        } catch (ExecutionException e) {
            outcome = givenUp(api, asked);
        }
        if (outcome != CriaApi.Outcome.OK) {
            Notes.showFailure(app, message, button, outcome, unsure);
            return;
        }
        Notes.dismiss(app, message);
        NativePlugin.changed(message.taskId);
        // Dealt with: it isn't unread in the list any more. After the
        // answer, and not part of it: when this is slow or fails, the
        // notification only stays marked unread. In what is left of the
        // receiver's time, and no longer: once the receiver is done,
        // Android may stop the app, and a request begun then with it.
        if (message.notificationId == 0) {
            return;
        }
        CriaApi reading = new CriaApi(Sessions.of(app), Sessions.http());
        Future<CriaApi.Outcome> read = WORK.submit(() -> reading.read(message.notificationId, message.userId));
        try {
            read.get(Math.max(0, until - System.nanoTime()), TimeUnit.NANOSECONDS);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            givenUp(reading, read);
        } catch (TimeoutException | ExecutionException e) {
            givenUp(reading, read);
        }
    }

    private static CriaApi.Outcome press(CriaApi api, PushMessage message, String button) {
        return PushMessage.DONE.equals(button)
            ? api.done(message.taskId, message.userId)
            : api.snooze(message.taskId, CriaApi.SNOOZE_MINUTES, message.userId);
    }
}
