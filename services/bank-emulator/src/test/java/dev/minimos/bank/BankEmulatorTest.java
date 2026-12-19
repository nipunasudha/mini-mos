package dev.minimos.bank;

import static org.assertj.core.api.Assertions.assertThat;
import static org.awaitility.Awaitility.await;

import com.sun.net.httpserver.HttpServer;
import java.io.IOException;
import java.net.InetSocketAddress;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.Arrays;
import java.util.List;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.CopyOnWriteArrayList;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.Test;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.web.server.LocalServerPort;
import org.springframework.boot.testcontainers.service.connection.ServiceConnection;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.testcontainers.junit.jupiter.Container;
import org.testcontainers.junit.jupiter.Testcontainers;
import org.testcontainers.postgresql.PostgreSQLContainer;

/** The whole service over real HTTP: a throwaway Postgres on one side, a fake ledger on the other. */
@Testcontainers
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT,
        properties = {"bank.settle-delay=200ms", "bank.admin-api-enabled=true"})
class BankEmulatorTest {

    @Container
    @ServiceConnection
    static final PostgreSQLContainer postgres = new PostgreSQLContainer("postgres:19.0-alpine");

    /** Every webhook body the fake ledger received, in order. */
    static final List<String> webhooks = new CopyOnWriteArrayList<>();
    /** Payment IDs whose first webhook the fake ledger answers with a 500. */
    static final Set<String> failOnce = ConcurrentHashMap.newKeySet();
    static final HttpServer ledger = startLedger();

    @LocalServerPort
    int port;

    @DynamicPropertySource
    static void ledgerUrl(DynamicPropertyRegistry registry) {
        registry.add("bank.ledger-url", () -> "http://localhost:" + ledger.getAddress().getPort());
    }

    @AfterAll
    static void stopLedger() {
        ledger.stop(0);
    }

    @Test
    void settlesAndReportsOnce() {
        UUID id = UUID.randomUUID();
        HttpResponse<String> first = pay(id, "c-settle", "4500");
        assertThat(first.statusCode()).isEqualTo(202);
        assertThat(first.body()).contains("\"status\":\"accepted\"");

        await().untilAsserted(() -> assertThat(webhooksFor(id)).hasSize(1));
        assertThat(webhooksFor(id).getFirst()).contains("\"result\":\"settled\"").doesNotContain("reason");

        HttpResponse<String> repeat = pay(id, "c-settle", "4500");
        assertThat(repeat.statusCode()).isEqualTo(200);
        assertThat(repeat.body()).contains("\"status\":\"settled\"");
        // Longer than the 5 second retry delay: a reported payment is never reported again.
        await().during(Duration.ofSeconds(6)).atMost(Duration.ofSeconds(8))
                .until(() -> webhooksFor(id).size() == 1);
    }

    @Test
    void refusesAReusedIdWithDifferentDetails() {
        UUID id = UUID.randomUUID();
        pay(id, "c-reuse", "4500");
        assertThat(pay(id, "c-reuse", "4501").statusCode()).isEqualTo(422);
        assertThat(send("GET", "/v1/payments/" + id, "").body()).contains("\"amount_cents\":4500");
    }

    @Test
    void returnsOnlyAsManyPaymentsAsAsked() {
        assertThat(send("PUT", "/v1/admin/returns/c-return", "{\"count\":1}").statusCode()).isEqualTo(204);
        UUID first = UUID.randomUUID();
        pay(first, "c-return", "4500");
        await().untilAsserted(() -> assertThat(webhooksFor(first)).hasSize(1));
        assertThat(webhooksFor(first).getFirst())
                .contains("\"result\":\"returned\"", "\"reason\":\"account_closed\"");

        UUID second = UUID.randomUUID();
        pay(second, "c-return", "4500");
        await().untilAsserted(() -> assertThat(webhooksFor(second)).hasSize(1));
        assertThat(webhooksFor(second).getFirst()).contains("\"result\":\"settled\"");
    }

    @Test
    void showsPaymentsAndReturnRules() {
        send("PUT", "/v1/admin/returns/c-state", "{\"count\":2}");
        send("PUT", "/v1/admin/returns/c-state-cleared", "{\"count\":0}");
        UUID id = UUID.randomUUID();
        pay(id, "c-state", "4500");
        String accepted = statePayment(id);
        assertThat(accepted).contains("\"reference\":\"c-state\"", "\"amount_cents\":4500", "\"created_at\":\"", "\"settle_at\":\"");

        // Once the ledger has confirmed the webhook, and one of the two returns is used up.
        await().untilAsserted(() -> assertThat(statePayment(id))
                .contains("\"status\":\"returned\"", "\"reason\":\"account_closed\"", "\"notified_at\":\""));
        assertThat(send("GET", "/v1/admin/state", "").body())
                .contains("{\"reference\":\"c-state\",\"remaining\":1}")
                .doesNotContain("c-state-cleared");
    }

    /** The one payment's JSON object out of the state. */
    private String statePayment(UUID id) {
        HttpResponse<String> response = send("GET", "/v1/admin/state", "");
        assertThat(response.statusCode()).isEqualTo(200);
        return response.body().lines().flatMap(b -> Arrays.stream(b.split("(?=\\{)")))
                .filter(o -> o.contains(id.toString())).findFirst().orElseThrow();
    }

    @Test
    void retriesAFailedWebhook() {
        UUID id = UUID.randomUUID();
        failOnce.add(id.toString());
        pay(id, "c-retry", "4500");
        await().atMost(Duration.ofSeconds(15)).untilAsserted(() -> assertThat(webhooksFor(id)).hasSize(2));
        assertThat(webhooksFor(id).get(0)).isEqualTo(webhooksFor(id).get(1));
    }

    @Test
    void rejectsBadRequests() {
        UUID id = UUID.randomUUID();
        assertThat(pay(id, "c-bad", "0").statusCode()).isEqualTo(400);
        assertThat(pay(id, "c-bad", "-5").statusCode()).isEqualTo(400);
        assertThat(pay(id, "c-bad", "10.5").statusCode()).isEqualTo(400); // never rounded
        assertThat(pay(id, " ", "100").statusCode()).isEqualTo(400);
        assertThat(send("POST", "/v1/payments", "not json").statusCode()).isEqualTo(400);
        assertThat(send("GET", "/v1/payments/" + id, "").statusCode()).isEqualTo(404); // nothing was stored
        assertThat(send("GET", "/v1/payments/not-a-uuid", "").statusCode()).isEqualTo(400);
    }

    @Test
    void servesThePathsTheChartExpects() {
        assertThat(send("GET", "/healthz", "").statusCode()).isEqualTo(200);
        assertThat(send("GET", "/readyz", "").statusCode()).isEqualTo(200);
        assertThat(send("GET", "/metrics", "").body()).contains("jvm_memory_used_bytes");
    }

    private HttpResponse<String> pay(UUID id, String reference, String amount) {
        return send("POST", "/v1/payments", """
                {"payment_id":"%s","reference":"%s","payee":"Telco","amount_cents":%s}"""
                .formatted(id, reference, amount));
    }

    private HttpResponse<String> send(String method, String path, String body) {
        HttpRequest request = HttpRequest.newBuilder(URI.create("http://localhost:" + port + path))
                .header("Content-Type", "application/json")
                .method(method, HttpRequest.BodyPublishers.ofString(body))
                .build();
        try (HttpClient client = HttpClient.newHttpClient()) {
            return client.send(request, HttpResponse.BodyHandlers.ofString());
        } catch (IOException | InterruptedException e) {
            throw new IllegalStateException(e);
        }
    }

    private static List<String> webhooksFor(UUID id) {
        return webhooks.stream().filter(b -> b.contains(id.toString())).toList();
    }

    private static HttpServer startLedger() {
        try {
            HttpServer server = HttpServer.create(new InetSocketAddress("localhost", 0), 0);
            server.createContext("/v1/bank/payment-results", exchange -> {
                String body = new String(exchange.getRequestBody().readAllBytes(), StandardCharsets.UTF_8);
                webhooks.add(body);
                boolean fail = failOnce.removeIf(body::contains);
                exchange.sendResponseHeaders(fail ? 500 : 200, -1);
                exchange.close();
            });
            server.start();
            return server;
        } catch (IOException e) {
            throw new IllegalStateException(e);
        }
    }
}
