package dev.minimos.bank;

import com.fasterxml.jackson.annotation.JsonInclude;
import java.util.UUID;

/** status is accepted, settled or returned; reason is only present when returned. */
@JsonInclude(JsonInclude.Include.NON_NULL)
record Payment(UUID paymentId, String reference, String payee, long amountCents, String status, String reason) {

    boolean matches(PaymentRequest r) {
        return reference.equals(r.reference()) && payee.equals(r.payee()) && amountCents == r.amountCents();
    }
}
