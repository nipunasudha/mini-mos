package dev.minimos.bank;

import com.fasterxml.jackson.annotation.JsonInclude;
import io.micrometer.core.instrument.MeterRegistry;
import java.util.Optional;
import java.util.UUID;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.http.MediaType;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;
import org.springframework.web.client.RestClient;
import org.springframework.web.client.RestClientException;

/** What the bank does on its own time: decide due payments, then report the results. */
@Component
class PaymentJobs {

    private static final Logger log = LoggerFactory.getLogger(PaymentJobs.class);

    @JsonInclude(JsonInclude.Include.NON_NULL)
    record PaymentResult(UUID paymentId, String result, String reason) {}

    private final PaymentStore store;
    private final RestClient ledger;
    private final MeterRegistry metrics;

    PaymentJobs(PaymentStore store, RestClient.Builder http, BankProperties config, MeterRegistry metrics) {
        this.store = store;
        this.ledger = http.baseUrl(config.ledgerUrl()).build();
        this.metrics = metrics;
    }

    @Scheduled(fixedDelay = 250)
    void decide() {
        Optional<Payment> next;
        while ((next = store.decideNext()).isPresent()) {
            Payment p = next.get();
            metrics.counter("bank.payments", "result", p.status()).increment();
            log.info("payment {} {}", p.paymentId(), p.status());
        }
    }

    @Scheduled(fixedDelay = 250)
    void notifyLedger() {
        Optional<Payment> next;
        while ((next = store.claimNotification()).isPresent()) {
            Payment p = next.get();
            try {
                ledger.post().uri("/v1/bank/payment-results")
                        .contentType(MediaType.APPLICATION_JSON)
                        .body(new PaymentResult(p.paymentId(), p.status(), p.reason()))
                        .retrieve()
                        .toBodilessEntity();
                store.markNotified(p.paymentId());
            } catch (RestClientException e) { // not 2xx, or unreachable; the retry is already booked
                log.warn("webhook for payment {} failed, will retry: {}", p.paymentId(), e.getMessage());
            }
        }
    }
}
