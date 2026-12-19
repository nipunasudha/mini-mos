package dev.minimos.bank;

import java.util.Optional;
import java.util.UUID;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.stereotype.Repository;
import org.springframework.transaction.annotation.Transactional;

/** All the SQL. SKIP LOCKED lets several replicas run the jobs without taking the same payment. */
@Repository
class PaymentStore {

    private static final String COLUMNS = "id AS payment_id, reference, payee, amount_cents, status, reason";

    private final JdbcClient jdbc;
    private final BankProperties config;

    PaymentStore(JdbcClient jdbc, BankProperties config) {
        this.jdbc = jdbc;
        this.config = config;
    }

    /** Returns false if the payment ID already exists; nothing is changed then. */
    boolean insert(PaymentRequest r) {
        return jdbc.sql("""
                INSERT INTO payments (id, reference, payee, amount_cents, settle_at)
                VALUES (:id, :reference, :payee, :amount, now() + :delayMs * interval '1 millisecond')
                ON CONFLICT (id) DO NOTHING""")
                .param("id", r.paymentId())
                .param("reference", r.reference())
                .param("payee", r.payee())
                .param("amount", r.amountCents())
                .param("delayMs", config.settleDelay().toMillis())
                .update() == 1;
    }

    Optional<Payment> find(UUID id) {
        return jdbc.sql("SELECT " + COLUMNS + " FROM payments WHERE id = :id")
                .param("id", id)
                .query(Payment.class)
                .optional();
    }

    void returnNext(String reference, int count) {
        jdbc.sql("""
                INSERT INTO return_rules (reference, remaining) VALUES (:reference, :count)
                ON CONFLICT (reference) DO UPDATE SET remaining = excluded.remaining""")
                .param("reference", reference)
                .param("count", count)
                .update();
    }

    /**
     * Settles or returns one payment that is due. Using up a return rule and marking the
     * payment happen in one transaction, so a crash cannot use up a rule for nothing.
     */
    @Transactional
    public Optional<Payment> decideNext() {
        Optional<Payment> due = jdbc.sql("SELECT " + COLUMNS + """
                 FROM payments WHERE status = 'accepted' AND settle_at <= now()
                ORDER BY settle_at LIMIT 1 FOR UPDATE SKIP LOCKED""")
                .query(Payment.class)
                .optional();
        return due.map(p -> {
            boolean returned = jdbc.sql(
                    "UPDATE return_rules SET remaining = remaining - 1 WHERE reference = :reference AND remaining > 0")
                    .param("reference", p.reference())
                    .update() == 1;
            return jdbc.sql("UPDATE payments SET status = :status, reason = :reason WHERE id = :id RETURNING " + COLUMNS)
                    .param("status", returned ? "returned" : "settled")
                    .param("reason", returned ? "account_closed" : null)
                    .param("id", p.paymentId())
                    .query(Payment.class)
                    .single();
        });
    }

    /**
     * Takes one decided payment to report, and books its next attempt 5 seconds from now
     * before the webhook is even called. If the call fails or we crash, the retry is
     * already scheduled, and no transaction stays open during the HTTP call.
     */
    Optional<Payment> claimNotification() {
        return jdbc.sql("""
                UPDATE payments SET next_notify_at = now() + interval '5 seconds'
                WHERE id = (SELECT id FROM payments
                            WHERE status <> 'accepted' AND notified_at IS NULL AND next_notify_at <= now()
                            ORDER BY next_notify_at LIMIT 1 FOR UPDATE SKIP LOCKED)
                RETURNING\s""" + COLUMNS)
                .query(Payment.class)
                .optional();
    }

    /** The 50 newest payments, and the return rules that are not used up. */
    BankState state() {
        return new BankState(
                jdbc.sql("SELECT " + COLUMNS + """
                        , created_at, settle_at, notified_at
                        FROM payments ORDER BY created_at DESC, id LIMIT 50""")
                        .query(BankState.PaymentRow.class)
                        .list(),
                jdbc.sql("SELECT reference, remaining FROM return_rules WHERE remaining > 0 ORDER BY reference")
                        .query(BankState.ReturnRule.class)
                        .list());
    }

    void markNotified(UUID id) {
        jdbc.sql("UPDATE payments SET notified_at = now() WHERE id = :id").param("id", id).update();
    }
}
