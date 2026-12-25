package app.cria.android;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertNull;
import static org.junit.Assert.assertThrows;

import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.util.Base64;
import java.util.HashMap;
import java.util.Map;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.atomic.AtomicReference;
import mockwebserver3.MockResponse;
import mockwebserver3.MockWebServer;
import mockwebserver3.RecordedRequest;
import okhttp3.OkHttpClient;
import org.junit.After;
import org.junit.Before;
import org.junit.Test;

public class SessionTest {

    /** What a phone keeps, in memory. */
    static final class MemoryStore implements SessionStore {

        final Map<String, String> kept = new HashMap<>();

        @Override
        public synchronized String get(String name) {
            return kept.get(name);
        }

        @Override
        public synchronized void set(Map<String, String> values) {
            for (Map.Entry<String, String> value : values.entrySet()) {
                if (value.getValue() == null) {
                    kept.remove(value.getKey());
                } else {
                    kept.put(value.getKey(), value.getValue());
                }
            }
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
    public void withoutASignInThereIsNoToken() {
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
        assertEquals("/api/v1/oauth/token", asked.getUrl().encodedPath());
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
    public void aRefusalEndsTheSignIn() {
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
    public void anAnswerWithoutATokenChangesNothing() {
        session.begin(address(), "first");
        server.enqueue(new MockResponse.Builder().code(200).body("<html>a gate's page</html>").build());
        assertThrows(IOException.class, session::access);
        server.enqueue(new MockResponse.Builder().code(200).body("{}").build());
        assertThrows(IOException.class, session::access);
        assertEquals("first", store.get("refresh"));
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
        server.enqueue(tokens("access-1", "second", 600));

        CountDownLatch go = new CountDownLatch(1);
        AtomicReference<String> other = new AtomicReference<>();
        Thread thread = new Thread(() -> {
            try {
                go.await();
                other.set(session.access());
            } catch (Exception e) {
                other.set("failed: " + e);
            }
        });
        thread.start();
        go.countDown();
        String mine = session.access();
        thread.join();

        assertEquals("access-1", mine);
        assertEquals("access-1", other.get());
        assertEquals(1, server.getRequestCount());
    }

    @Test
    public void readsWhoseTokenItIs() {
        String payload = Base64.getUrlEncoder().withoutPadding().encodeToString("{\"id\":42,\"type\":1}".getBytes(StandardCharsets.UTF_8));
        assertEquals(42, Session.personOf("head." + payload + ".signature"));
        assertEquals(0, Session.personOf("not a token"));
        assertEquals(0, Session.personOf("a.!!!.c"));
        assertEquals(0, Session.personOf("a." + Base64.getUrlEncoder().encodeToString("[]".getBytes(StandardCharsets.UTF_8)) + ".c"));
    }
}
