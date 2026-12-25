package app.cria.android;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertNull;

import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.util.Base64;
import mockwebserver3.MockResponse;
import mockwebserver3.MockWebServer;
import mockwebserver3.RecordedRequest;
import okhttp3.OkHttpClient;
import org.json.JSONObject;
import org.junit.After;
import org.junit.Before;
import org.junit.Test;

public class CriaApiTest {

    private MockWebServer server;
    private SessionTest.MemoryStore store;
    private Session session;
    private CriaApi api;

    /** A token as the server writes one, for a person. */
    private static String tokenOf(long person) {
        String payload = Base64.getUrlEncoder().withoutPadding().encodeToString(("{\"id\":" + person + ",\"type\":1}").getBytes(StandardCharsets.UTF_8));
        return "head." + payload + ".signature";
    }

    private static MockResponse tokens(String access, String refresh) {
        return new MockResponse.Builder()
            .code(200)
            .body("{\"access_token\":\"" + access + "\",\"token_type\":\"bearer\",\"expires_in\":600,\"refresh_token\":\"" + refresh + "\"}")
            .build();
    }

    private static MockResponse status(int code) {
        return new MockResponse.Builder().code(code).body("{}").build();
    }

    @Before
    public void setUp() throws IOException {
        server = new MockWebServer();
        server.start();
        store = new SessionTest.MemoryStore();
        session = new Session(store, new OkHttpClient(), () -> 1_000_000);
        api = new CriaApi(session, new OkHttpClient());
        String url = server.url("/").toString();
        session.begin(url.substring(0, url.length() - 1), "first");
    }

    @After
    public void tearDown() {
        server.close();
    }

    @Test
    public void checksATaskOffAsWhoeverIsSignedIn() throws Exception {
        server.enqueue(tokens(tokenOf(2), "second"));
        server.enqueue(status(200));

        assertEquals(CriaApi.Outcome.OK, api.done(7, 2));

        server.takeRequest(); // the swap
        RecordedRequest sent = server.takeRequest();
        assertEquals("PATCH", sent.getMethod());
        assertEquals("/api/v2/tasks/7", sent.getUrl().encodedPath());
        assertEquals("Bearer " + tokenOf(2), sent.getHeaders().get("Authorization"));
        assertEquals("application/merge-patch+json", sent.getHeaders().get("Content-Type").split(";")[0]);
        assertEquals("{\"done\":true}", sent.getBody().utf8());
    }

    @Test
    public void snoozesAndMarksRead() throws Exception {
        server.enqueue(tokens(tokenOf(2), "second"));
        server.enqueue(status(200));
        server.enqueue(status(200));

        assertEquals(CriaApi.Outcome.OK, api.snooze(7, CriaApi.SNOOZE_MINUTES, 2));
        assertEquals(CriaApi.Outcome.OK, api.read(31, 2));

        server.takeRequest();
        RecordedRequest snooze = server.takeRequest();
        assertEquals("POST", snooze.getMethod());
        assertEquals("/api/v2/tasks/7/snooze", snooze.getUrl().encodedPath());
        assertEquals("{\"minutes\":60}", snooze.getBody().utf8());
        RecordedRequest read = server.takeRequest();
        assertEquals("PUT", read.getMethod());
        assertEquals("/api/v2/notifications/31", read.getUrl().encodedPath());
        assertEquals("{\"read\":true}", read.getBody().utf8());
    }

    @Test
    public void doesNothingForAPushThatIsSomeoneElses() {
        server.enqueue(tokens(tokenOf(2), "second"));
        assertEquals(CriaApi.Outcome.SIGNED_OUT, api.done(7, 3));
        // The swap, and no request about the task.
        assertEquals(1, server.getRequestCount());
    }

    @Test
    public void doesNothingForAPushThatNamesNobody() {
        server.enqueue(tokens(tokenOf(2), "second"));
        assertEquals(CriaApi.Outcome.SIGNED_OUT, api.done(7, 0));
        assertEquals(CriaApi.Outcome.SIGNED_OUT, api.snooze(7, 60, 0));
        assertEquals(CriaApi.Outcome.SIGNED_OUT, api.read(31, 0));
        // The swap, and no request about the task.
        assertEquals(1, server.getRequestCount());
    }

    @Test
    public void asksNothingMoreOnceGivenUp() {
        api.giveUp();
        server.enqueue(tokens(tokenOf(2), "second"));
        assertEquals(CriaApi.Outcome.FAILED, api.done(7, 2));
        // The swap for a token, which changes nothing; the request about the task is never taken by the server.
        assertEquals(1, server.getRequestCount());
    }

    @Test
    public void doesNothingWhenNobodyIsSignedIn() throws Exception {
        session.end();
        assertEquals(CriaApi.Outcome.SIGNED_OUT, api.done(7, 2));
        assertEquals(0, server.getRequestCount());
    }

    @Test
    public void aTaskAlreadyCheckedOffIsDone() {
        server.enqueue(tokens(tokenOf(2), "second"));
        server.enqueue(status(304));
        assertEquals(CriaApi.Outcome.OK, api.done(7, 2));
    }

    @Test
    public void tellsARefusalFromAFailure() {
        server.enqueue(tokens(tokenOf(2), "second"));
        server.enqueue(status(404));
        server.enqueue(status(403));
        server.enqueue(status(500));
        server.enqueue(status(429));
        assertEquals(CriaApi.Outcome.REFUSED, api.done(7, 2));
        assertEquals(CriaApi.Outcome.REFUSED, api.done(7, 2));
        assertEquals(CriaApi.Outcome.FAILED, api.done(7, 2));
        assertEquals(CriaApi.Outcome.FAILED, api.done(7, 2));
    }

    @Test
    public void aServerThatIsAwayIsAFailure() {
        server.enqueue(tokens(tokenOf(2), "second"));
        server.close();
        assertEquals(CriaApi.Outcome.FAILED, api.done(7, 2));
    }

    @Test
    public void aTokenTheServerNoLongerTakesIsSwappedOnce() throws Exception {
        server.enqueue(tokens(tokenOf(2), "second"));
        server.enqueue(status(401));
        server.enqueue(tokens(tokenOf(2) + "x", "third"));
        server.enqueue(status(200));

        assertEquals(CriaApi.Outcome.OK, api.done(7, 2));
        assertEquals(4, server.getRequestCount());
        assertEquals("third", store.get("refresh"));
    }

    @Test
    public void aSignInTheServerEndedIsSignedOut() {
        server.enqueue(tokens(tokenOf(2), "second"));
        server.enqueue(status(401));
        server.enqueue(status(400)); // the swap is refused
        assertEquals(CriaApi.Outcome.SIGNED_OUT, api.done(7, 2));
        assertNull(session.server());
    }

    @Test
    public void subscribes() throws Exception {
        server.enqueue(tokens(tokenOf(2), "second"));
        server.enqueue(new MockResponse.Builder().code(200).body("{\"subscribed\":false}").build());
        server.enqueue(new MockResponse.Builder().code(200).body("{\"subscribed\":true,\"subscription\":{\"id\":1}}").build());
        server.enqueue(status(503));
        server.enqueue(status(422));
        server.enqueue(status(502));

        assertEquals(CriaApi.Subscribing.CODE_SENT, api.subscribe("token-1", "A phone"));
        assertEquals(CriaApi.Subscribing.ON, api.subscribe("token-1", "A phone"));
        assertEquals(CriaApi.Subscribing.NOT_SET_UP, api.subscribe("token-1", "A phone"));
        assertEquals(CriaApi.Subscribing.NOT_SET_UP, api.subscribe("token-1", "A phone"));
        assertEquals(CriaApi.Subscribing.FAILED, api.subscribe("token-1", "A phone"));

        server.takeRequest();
        RecordedRequest sent = server.takeRequest();
        assertEquals("POST", sent.getMethod());
        assertEquals("/api/v2/push/devices", sent.getUrl().encodedPath());
        JSONObject said = new JSONObject(sent.getBody().utf8());
        assertEquals(2, said.length());
        assertEquals("token-1", said.getString("token"));
        assertEquals("A phone", said.getString("label"));
    }

    @Test
    public void sendsTheCodeBack() throws Exception {
        server.enqueue(tokens(tokenOf(2), "second"));
        server.enqueue(status(201));

        assertEquals(CriaApi.Outcome.OK, api.confirm("token-1", "c0de"));

        server.takeRequest();
        RecordedRequest sent = server.takeRequest();
        assertEquals("/api/v2/push/devices/confirm", sent.getUrl().encodedPath());
        JSONObject said = new JSONObject(sent.getBody().utf8());
        assertEquals(2, said.length());
        assertEquals("token-1", said.getString("token"));
        assertEquals("c0de", said.getString("code"));
    }
}
