package app.cria.android;

import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertTrue;

import org.junit.Test;

public class PushesTest {

    @Test
    public void aNewTokenIsToldOnlyInPlaceOfOneTheServerHas() {
        assertTrue(Pushes.replaces(true, "old-token", "new-token"));
        // The first token of a phone that is turning notifications on:
        // whoever turned them on tells the server, once.
        assertFalse(Pushes.replaces(true, null, "new-token"));
        // The same one again changes nothing.
        assertFalse(Pushes.replaces(true, "new-token", "new-token"));
        // Nothing is told for a phone that doesn't want notifications.
        assertFalse(Pushes.replaces(false, "old-token", "new-token"));
        assertFalse(Pushes.replaces(false, null, "new-token"));
    }
}
