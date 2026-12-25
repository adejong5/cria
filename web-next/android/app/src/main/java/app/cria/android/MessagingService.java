package app.cria.android;

import androidx.annotation.NonNull;
import com.google.firebase.messaging.FirebaseMessagingService;
import com.google.firebase.messaging.RemoteMessage;

/**
 * What Firebase brings the app: a push from the person's server, and a new
 * registration token now and then. Android starts this for each, also
 * while the app isn't running, on a thread of its own.
 */
public class MessagingService extends FirebaseMessagingService {

    @Override
    public void onMessageReceived(@NonNull RemoteMessage remote) {
        String json = remote.getData().get("cria");
        if (json == null) {
            // Not a message of a Cria server's: nothing is shown for it.
            return;
        }
        PushMessage message = PushMessage.read(json);
        if (PushMessage.CONFIRM.equals(message.type)) {
            Pushes.confirm(this, message);
            return;
        }
        // Nothing is shown on a phone where notifications were turned off:
        // a message may still be on its way then.
        if (!new PushStore(this).wanted()) {
            return;
        }
        // Shown only to the person it is for: someone else may be signed in
        // on this phone by now, or nobody. One that names nobody is for
        // nobody: its buttons would act for whoever is here.
        long person = Sessions.of(this).person();
        if (person == 0 || message.userId != person) {
            return;
        }
        Notes.show(this, message, json);
        NativePlugin.changed(0);
    }

    @Override
    public void onNewToken(@NonNull String token) {
        PushStore store = new PushStore(this);
        store.setToken(token);
        // The old token gets nothing any more: the server hears of the new one.
        if (store.wanted()) {
            Pushes.subscribe(this, token);
        }
    }
}
