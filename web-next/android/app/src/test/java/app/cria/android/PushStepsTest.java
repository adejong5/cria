package app.cria.android;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertNull;
import static org.junit.Assert.assertTrue;

import java.nio.charset.StandardCharsets;
import java.util.Base64;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;
import mockwebserver3.MockResponse;
import mockwebserver3.MockWebServer;
import mockwebserver3.RecordedRequest;
import okhttp3.OkHttpClient;
import org.junit.After;
import org.junit.Before;
import org.junit.Test;

public class PushStepsTest {

    /** What a phone keeps about its pushes, in memory. */
    static final class Memory implements PushMemory {

        boolean wanted;
        String token;
        String subscribed;

        @Override
        public synchronized boolean wanted() {
            return wanted;
        }

        @Override
        public synchronized void setWanted(boolean wanted) {
            this.wanted = wanted;
        }

        @Override
        public synchronized String token() {
            return token;
        }

        @Override
        public synchronized void setToken(String token) {
            this.token = token;
        }

        @Override
        public synchronized String subscribed() {
            return subscribed;
        }

        @Override
        public synchronized void setSubscribed(String token) {
            this.subscribed = token;
        }
    }

    private MockWebServer server;
    private Memory store;
    private AtomicInteger said;
    private PushSteps steps;

    private static MockResponse answer(int code, String body) {
        return new MockResponse.Builder().code(code).body(body).build();
    }

    @Before
    public void setUp() throws Exception {
        server = new MockWebServer();
        server.start();
        Session session = new Session(new SessionTest.MemoryStore(), new OkHttpClient(), () -> 1_000_000);
        String url = server.url("/").toString();
        session.begin(url.substring(0, url.length() - 1), "first");
        // Signed in, with a token at hand: the requests below are the steps' own.
        String payload = Base64.getUrlEncoder().withoutPadding().encodeToString("{\"id\":2}".getBytes(StandardCharsets.UTF_8));
        server.enqueue(answer(200, "{\"access_token\":\"head." + payload + ".sig\",\"expires_in\":600,\"refresh_token\":\"second\"}"));
        session.access();
        server.takeRequest();

        store = new Memory();
        said = new AtomicInteger();
        steps = new PushSteps(store, new CriaApi(session, new OkHttpClient()), "A phone", said::incrementAndGet);
    }

    @After
    public void tearDown() {
        server.close();
    }

    @Test
    public void subscribesATokenTheServerHasAlready() throws Exception {
        assertFalse(steps.want());
        server.enqueue(answer(200, "{\"subscribed\":true}"));
        assertEquals(CriaApi.Subscribing.ON, steps.subscribe("token-1"));

        RecordedRequest sent = server.takeRequest();
        assertEquals("/api/v2/push/devices", sent.getUrl().encodedPath());
        assertEquals("token-1", steps.on());
        assertTrue(steps.want());
    }

    @Test
    public void isOnOnlyOnceTheCodeWasSentBack() throws Exception {
        steps.want();
        server.enqueue(answer(200, "{\"subscribed\":false}"));
        assertEquals(CriaApi.Subscribing.CODE_SENT, steps.subscribe("token-1"));
        assertNull(steps.on());
        assertEquals("token-1", store.token());

        server.enqueue(answer(200, "{}"));
        steps.confirm("c0de");
        server.takeRequest();
        RecordedRequest sent = server.takeRequest();
        assertEquals("/api/v2/push/devices/confirm", sent.getUrl().encodedPath());
        assertTrue(sent.getBody().utf8().contains("c0de"));
        assertEquals("token-1", steps.on());
        assertEquals(1, said.get());
    }

    @Test
    public void aCodeTheServerDoesNotTakeSubscribesNothing() {
        steps.want();
        store.setToken("token-1");
        server.enqueue(answer(403, "{}"));
        steps.confirm("not-the-code");
        assertNull(steps.on());
        assertEquals(0, said.get());
    }

    @Test
    public void asksTheServerNothingForAPhoneThatDoesNotWantNotifications() {
        assertEquals(CriaApi.Subscribing.FAILED, steps.subscribe("token-1"));
        store.setToken("token-1");
        steps.confirm("c0de");
        steps.newToken("token-2");
        assertEquals(0, server.getRequestCount() - 1);
        assertNull(store.subscribed());
        // A token that came unasked is not kept either.
        assertEquals("token-1", store.token());
    }

    @Test
    public void keepsNothingOfAnAnswerThatComesAfterThePhoneLeft() throws Exception {
        steps.want();
        // The server takes its time; the phone leaves meanwhile.
        server.enqueue(new MockResponse.Builder().code(200).headersDelay(400, TimeUnit.MILLISECONDS).body("{\"subscribed\":true}").build());
        Thread asking = new Thread(() -> steps.subscribe("token-1"));
        asking.start();
        long deadline = System.currentTimeMillis() + 5000;
        while (server.getRequestCount() < 2 && System.currentTimeMillis() < deadline) {
            Thread.sleep(5);
        }
        // Leaving doesn't wait for the request.
        long before = System.currentTimeMillis();
        assertTrue(steps.leave());
        assertTrue(System.currentTimeMillis() - before < 300);
        asking.join();

        assertFalse(store.wanted());
        assertNull(store.token());
        assertNull(store.subscribed());
        assertNull(steps.on());
    }

    @Test
    public void keepsNothingOfACodeSentBackAfterThePhoneLeft() throws Exception {
        steps.want();
        store.setToken("token-1");
        server.enqueue(new MockResponse.Builder().code(200).headersDelay(400, TimeUnit.MILLISECONDS).body("{}").build());
        Thread confirming = new Thread(() -> steps.confirm("c0de"));
        confirming.start();
        long deadline = System.currentTimeMillis() + 5000;
        while (server.getRequestCount() < 2 && System.currentTimeMillis() < deadline) {
            Thread.sleep(5);
        }
        steps.leave();
        confirming.join();

        assertNull(store.subscribed());
        assertEquals(0, said.get());
    }

    @Test
    public void hasNothingToGiveBackWhenNotificationsWereNeverOn() {
        assertFalse(steps.leave());
        steps.want();
        assertTrue(steps.leave());
    }

    @Test
    public void tellsTheServerANewTokenOnlyInPlaceOfOneItHas() throws Exception {
        // The first token of a phone that is turning notifications on:
        // whoever turned them on tells the server, once.
        steps.want();
        steps.newToken("token-1");
        assertEquals(1, server.getRequestCount());
        assertEquals("token-1", store.token());

        // The same one again changes nothing.
        store.setSubscribed("token-1");
        steps.newToken("token-1");
        assertEquals(1, server.getRequestCount());

        // One that takes its place is told.
        server.enqueue(answer(200, "{\"subscribed\":true}"));
        steps.newToken("token-2");
        assertEquals(2, server.getRequestCount());
        assertEquals("token-2", steps.on());

        assertTrue(PushSteps.replaces("old", "new"));
        assertFalse(PushSteps.replaces(null, "new"));
        assertFalse(PushSteps.replaces("new", "new"));
    }
}
