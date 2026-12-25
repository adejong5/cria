package app.cria.android;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertTrue;

import java.util.Arrays;
import java.util.Collections;
import org.junit.Test;

public class PushMessageTest {

    @Test
    public void readsAReminder() {
        PushMessage m = PushMessage.read(
            "{\"type\":\"task.reminder\",\"title\":\" Water the plants \",\"body\":\"Home\",\"url\":\"https://cria.example.com/tasks/7\"," +
            "\"task_id\":7,\"notification_id\":31,\"user_id\":2,\"actions\":[\"done\",\"snooze\"]}"
        );
        assertEquals("task.reminder", m.type);
        assertEquals("Water the plants", m.title);
        assertEquals("Home", m.body);
        assertEquals(7, m.taskId);
        assertEquals(31, m.notificationId);
        assertEquals(2, m.userId);
        assertEquals(Arrays.asList("done", "snooze"), m.buttons);
        assertEquals("", m.code);
        assertEquals("cria:31", m.tag());
        assertEquals("/tasks/7", m.path());
        assertTrue(m.urgent());
    }

    @Test
    public void whatIsNoMessageStillReadsAsAPlainNote() {
        for (String json : new String[] { null, "", "not json", "[]", "{}", "{\"title\":7,\"task_id\":\"7\",\"actions\":\"done\"}" }) {
            PushMessage m = PushMessage.read(json);
            assertEquals("Cria", m.title);
            assertEquals("You have a new notification.", m.body);
            assertEquals(0, m.taskId);
            assertEquals(Collections.emptyList(), m.buttons);
            assertEquals("/notifications", m.path());
            assertFalse(m.urgent());
        }
    }

    @Test
    public void aTitleAloneHasNoBody() {
        assertEquals("", PushMessage.read("{\"title\":\"A comment\"}").body);
    }

    @Test
    public void buttonsAreForATaskAndOnlyTheOnesTheAppHas() {
        assertEquals(Collections.emptyList(), PushMessage.read("{\"title\":\"t\",\"actions\":[\"done\"]}").buttons);
        assertEquals(
            Collections.singletonList("done"),
            PushMessage.read("{\"title\":\"t\",\"task_id\":1,\"actions\":[\"done\",\"delete\",7,\"done\"]}").buttons
        );
    }

    @Test
    public void idsAreWholeAndAboveZero() {
        PushMessage m = PushMessage.read("{\"task_id\":-1,\"notification_id\":1.5,\"user_id\":0}");
        assertEquals(0, m.taskId);
        assertEquals(0, m.notificationId);
        assertEquals(0, m.userId);
    }

    @Test
    public void tagsAndPaths() {
        assertEquals("cria:task.undone.overdue:7", PushMessage.read("{\"type\":\"task.undone.overdue\",\"title\":\"t\",\"task_id\":7}").tag());
        assertEquals("cria:cria.test:", PushMessage.read("{\"type\":\"cria.test\",\"title\":\"t\"}").tag());
        assertEquals("/settings/notifications", PushMessage.read("{\"type\":\"cria.test\",\"title\":\"t\"}").path());
    }

    @Test
    public void readsACode() {
        PushMessage m = PushMessage.read("{\"type\":\"cria.confirm\",\"title\":\"\",\"code\":\"abc123\"}");
        assertEquals(PushMessage.CONFIRM, m.type);
        assertEquals("abc123", m.code);
        assertEquals(0, m.userId);
    }
}
