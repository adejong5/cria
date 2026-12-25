package app.cria.android;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertTrue;
import static org.junit.Assert.assertNull;
import static org.junit.Assert.assertThrows;

import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.util.Base64;
import java.util.HashMap;
import java.util.Map;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicReference;
import mockwebserver3.MockResponse;
import mockwebserver3.MockWebServer;
import mockwebserver3.RecordedRequest;
import okhttp3.OkHttpClient;
import org.junit.After;
import org.junit.Before;
import org.junit.Test;

public class SessionTest {

    /**
     * A store that fails as the phone's does (PrefsStore, on Android's
     * SharedPreferences): a write changes what the running app sees first,
     * and only then goes to the phone's storage, where it can fail. What
     * the app finds when it starts again is what was written.
     */
    static final class MemoryStore implements SessionStore {

        /** What the running app sees. */
        final Map<String, String> kept = new HashMap<>();
        /** What is on the phone's storage. */
        final Map<String, String> written = new HashMap<>();
        /** Whether writing fails, as a phone's storage can. */
        boolean fails;
        /** Whether even removing everything fails. */
        boolean wipeFails;

        /** The app starts again: it sees what was written. */
        synchronized void restart() {
            kept.clear();
            kept.putAll(written);
        }

        @Override
        public synchronized void wipe() throws NotKept {
            kept.clear();
            if (wipeFails) {
                throw new NotKept();
            }
            written.clear();
        }

        @Override
        public synchronized String get(String name) {
            return kept.get(name);
        }

        @Override
        public synchronized void set(Map<String, String> values) throws NotKept {
            for (Map.Entry<String, String> value : values.entrySet()) {
                if (value.getValue() == null) {
                    kept.remove(value.getKey());
                } else {
                    kept.put(value.getKey(), value.getValue());
                }
            }
            if (fails) {
                throw new NotKept();
            }
            written.clear();
            written.putAll(kept);
        }
    }

    private MockWebServer server;
    private MemoryStore store;
    private long now;
    private Session session;

    @Before
    public void setUp() throws IOException {
        server = new MockWebServer();
        server.start();
        store = new MemoryStore();
        now = 1_000_000;
        session = new Session(store, new OkHttpClient(), () -> now);
    }

    @After
    public void tearDown() {
        server.close();
    }

    private String address() {
        String url = server.url("/").toString();
        return url.substring(0, url.length() - 1);
    }

    private static MockResponse tokens(String access, String refresh, long lasts) {
        return new MockResponse.Builder()
            .code(200)
            .addHeader("Content-Type", "application/json")
            .body("{\"access_token\":\"" + access + "\",\"token_type\":\"bearer\",\"expires_in\":" + lasts + ",\"refresh_token\":\"" + refresh + "\"}")
            .build();
    }

    @Test
    public void withoutASignInThereIsNoToken() throws Exception {
        assertNull(session.server());
        assertThrows(Session.SignedOut.class, session::access);
        assertEquals(0, server.getRequestCount());
    }

    @Test
    public void swapsWhatItKeepsForATokenAndKeepsTheNextOne() throws Exception {
        session.begin(address(), "first");
        assertEquals(address(), session.server());
        server.enqueue(tokens("access-1", "second", 600));

        assertEquals("access-1", session.access());

        RecordedRequest asked = server.takeRequest();
        assertEquals("POST", asked.getMethod());
        assertEquals("/api/v2/oauth/token", asked.getUrl().encodedPath());
        assertEquals("grant_type=refresh_token&refresh_token=first", asked.getBody().utf8());
        assertEquals("second", store.get("refresh"));
    }

    @Test
    public void handsOutTheSameTokenWhileItWorks() throws Exception {
        session.begin(address(), "first");
        server.enqueue(tokens("access-1", "second", 600));
        assertEquals("access-1", session.access());

        now += 500_000; // 100 seconds are left: more than the margin
        assertEquals("access-1", session.access());
        assertEquals(1, server.getRequestCount());

        now += 50_000; // 50 seconds are left: swapped before it stops working
        server.enqueue(tokens("access-2", "third", 600));
        assertEquals("access-2", session.access());
        assertEquals("grant_type=refresh_token&refresh_token=second", takeSecond().getBody().utf8());
        assertEquals("third", store.get("refresh"));
    }

    private RecordedRequest takeSecond() throws InterruptedException {
        server.takeRequest();
        return server.takeRequest();
    }

    @Test
    public void aRefusalEndsTheSignIn() throws Exception {
        session.begin(address(), "first");
        server.enqueue(new MockResponse.Builder().code(400).body("{\"error\":\"invalid_grant\"}").build());

        assertThrows(Session.SignedOut.class, session::access);
        assertNull(session.server());
        assertNull(store.get("refresh"));
        // Nothing is asked again with what the server refused.
        assertThrows(Session.SignedOut.class, session::access);
        assertEquals(1, server.getRequestCount());
    }

    @Test
    public void aServerThatIsAwayLeavesTheSignInAsItIs() throws Exception {
        session.begin(address(), "first");
        server.enqueue(new MockResponse.Builder().code(502).build());
        assertThrows(IOException.class, session::access);
        server.enqueue(new MockResponse.Builder().code(429).build());
        assertThrows(IOException.class, session::access);
        assertEquals("first", store.get("refresh"));

        server.enqueue(tokens("access-1", "second", 600));
        assertEquals("access-1", session.access());
    }

    @Test
    public void anAnswerWithoutATokenChangesNothing() throws Exception {
        session.begin(address(), "first");
        server.enqueue(new MockResponse.Builder().code(200).body("<html>a gate's page</html>").build());
        assertThrows(IOException.class, session::access);
        server.enqueue(new MockResponse.Builder().code(200).body("{}").build());
        assertThrows(IOException.class, session::access);
        assertEquals("first", store.get("refresh"));
    }

    @Test
    public void anAnswerThatDoesNotSayHowLongItsTokenLastsIsReadFromTheToken() throws Exception {
        session.begin(address(), "first");
        // The clock of these tests stands at 1,000,000 ms: this token runs out ten minutes on.
        String payload = Base64.getUrlEncoder().withoutPadding().encodeToString("{\"id\":42,\"exp\":1600}".getBytes(StandardCharsets.UTF_8));
        String token = "head." + payload + ".signature";
        server.enqueue(new MockResponse.Builder().code(200).body("{\"access_token\":\"" + token + "\",\"refresh_token\":\"second\"}").build());

        assertEquals(token, session.access());
        assertEquals(token, session.access());
        assertEquals(1, server.getRequestCount());
        assertEquals("second", store.get("refresh"));
    }

    @Test
    public void aNewSignInForgetsTheOneBefore() throws Exception {
        session.begin(address(), "first");
        server.enqueue(tokens("access-1", "second", 600));
        session.access();

        session.begin(address(), "another");
        server.enqueue(tokens("access-2", "another-2", 600));
        assertEquals("access-2", session.access());
        assertEquals("grant_type=refresh_token&refresh_token=another", takeSecond().getBody().utf8());

        session.end();
        assertNull(session.server());
        assertEquals(0, store.kept.size());
    }

    /** The server takes each token once: two askers at once get one swap. */
    @Test
    public void twoAtOnceSwapOnce() throws Exception {
        session.begin(address(), "first");
        // The first answer takes its time; a second swap, if one were made, would get another token.
        server.enqueue(
            new MockResponse.Builder()
                .code(200)
                .headersDelay(500, TimeUnit.MILLISECONDS)
                .body("{\"access_token\":\"access-1\",\"expires_in\":600,\"refresh_token\":\"second\"}")
                .build()
        );
        server.enqueue(tokens("access-2", "third", 600));

        AtomicReference<String> other = new AtomicReference<>();
        Thread thread = new Thread(() -> {
            try {
                other.set(session.access());
            } catch (Exception e) {
                other.set("failed: " + e);
            }
        });
        thread.start();
        // Asked again while the first is still waiting for the server.
        long deadline = System.currentTimeMillis() + 5000;
        while (server.getRequestCount() == 0 && System.currentTimeMillis() < deadline) {
            Thread.sleep(5);
        }
        assertEquals(1, server.getRequestCount());
        String mine = session.access();
        thread.join();

        assertEquals("access-1", mine);
        assertEquals("access-1", other.get());
        assertEquals(1, server.getRequestCount());
    }

    @Test
    public void aSignInAtAnotherServerIsNotThisOnesToSee() throws Exception {
        session.begin(address(), "first");
        server.enqueue(tokens("access-1", "second", 600));
        assertEquals("access-1", session.access(address()));

        assertThrows(Session.SignedOut.class, () -> session.access("https://other.example.com"));
        // Forgotten, also for the server it was at.
        assertNull(session.server());
        assertThrows(Session.SignedOut.class, () -> session.access(address()));
        assertEquals(1, server.getRequestCount());
    }

    @Test
    public void withoutASignInNoServerHasAToken() throws Exception {
        assertThrows(Session.SignedOut.class, () -> session.access(address()));
        assertEquals(0, server.getRequestCount());
    }

    @Test
    public void aPhoneThatDoesNotKeepTheSignInSaysSo() throws Exception {
        store.fails = true;
        assertThrows(SessionStore.NotKept.class, () -> session.begin(address(), "first"));
        store.fails = false;
        session.begin(address(), "first");

        // The server gave a new token, which is the only one it takes next, and it was not written.
        server.enqueue(tokens("access-1", "second", 600));
        store.fails = true;
        assertThrows(SessionStore.NotKept.class, session::access);
        store.fails = false;

        // The running app has it, and goes on with it, asking the server nothing.
        assertEquals("access-1", session.access());
        assertEquals(1, server.getRequestCount());
        // Started again, it has the one the server has used up: the sign-in ends there.
        store.restart();
        assertEquals("first", store.get("refresh"));
        server.enqueue(new MockResponse.Builder().code(400).body("{}").build());
        assertThrows(Session.SignedOut.class, session::access);
    }

    @Test
    public void aSignInThatEndedIsGoneEvenWhenWritingFails() throws Exception {
        session.begin(address(), "first");
        store.fails = true;
        session.end();
        store.fails = false;
        store.restart();
        assertNull(store.get("refresh"));
        assertThrows(Session.SignedOut.class, session::access);

        // Only when nothing at all can be done is it said: the running
        // app has none, and one that starts again finds it.
        session.begin(address(), "second");
        store.fails = true;
        store.wipeFails = true;
        assertThrows(SessionStore.NotKept.class, session::end);
        assertNull(store.get("refresh"));
        store.restart();
        assertEquals("second", store.get("refresh"));
    }

    @Test
    public void whatIsNoAddressIsNoSignIn() throws Exception {
        assertTrue(Session.isAddress("https://cria.example.com"));
        assertTrue(Session.isAddress(address()));
        assertFalse(Session.isAddress(null));
        assertFalse(Session.isAddress(""));
        assertFalse(Session.isAddress("cria.example.com"));
        assertFalse(Session.isAddress("vikunja-cria://signed-in"));

        // Kept all the same, by an older build or by hand: it ends, and nothing is thrown past the caller.
        session.begin("not an address", "first");
        assertThrows(Session.SignedOut.class, session::access);
        assertNull(session.server());
    }

    @Test
    public void anAnswerWithoutEndIsNotReadToItsEnd() throws Exception {
        session.begin(address(), "first");
        StringBuilder endless = new StringBuilder("{\"access_token\":\"");
        for (int i = 0; i < 200_000; i++) {
            endless.append('a');
        }
        server.enqueue(new MockResponse.Builder().code(200).body(endless.append("\"}").toString()).build());

        // Cut off, it is no JSON: it counts as a server that can't be asked, and the sign-in stays.
        assertThrows(IOException.class, () -> session.access());
        server.enqueue(tokens("access-1", "second", 600));
        assertEquals("access-1", session.access());
    }


    @Test
    public void aTokenTheServerRefusedIsNotHandedOutAgain() throws Exception {
        session.begin(address(), "first");
        server.enqueue(tokens("access-1", "second", 600));
        assertEquals("access-1", session.access());

        session.refused("some other token");
        assertEquals("access-1", session.access());

        session.refused("access-1");
        server.enqueue(tokens("access-2", "third", 600));
        assertEquals("access-2", session.access());
    }

    @Test
    public void readsWhoseTokenItIs() {
        String payload = Base64.getUrlEncoder().withoutPadding().encodeToString("{\"id\":42,\"type\":1}".getBytes(StandardCharsets.UTF_8));
        assertEquals(42, Session.personOf("head." + payload + ".signature"));
        assertEquals(0, Session.personOf("not a token"));
        assertEquals(0, Session.personOf("a.!!!.c"));
        assertEquals(0, Session.personOf("a." + Base64.getUrlEncoder().encodeToString("[]".getBytes(StandardCharsets.UTF_8)) + ".c"));
    }

    @Test
    public void saysWhoIsSignedIn() throws Exception {
        assertEquals(0, session.person());
        session.begin(address(), "first");
        String payload = Base64.getUrlEncoder().withoutPadding().encodeToString("{\"id\":42}".getBytes(StandardCharsets.UTF_8));
        server.enqueue(tokens("head." + payload + ".signature", "second", 600));
        assertEquals(42, session.person());
        // Kept from then on: nothing more is asked, also when the token has run out.
        now += 3_600_000;
        assertEquals(42, session.person());
        assertEquals(1, server.getRequestCount());
        // A new sign-in is someone not yet known, and a server that is away doesn't say.
        session.begin(address(), "again");
        server.close();
        assertEquals(0, session.person());
        session.end();
        assertEquals(0, session.person());
    }

}
