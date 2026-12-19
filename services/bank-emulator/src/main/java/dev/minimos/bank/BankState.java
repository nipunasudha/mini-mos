package dev.minimos.bank;

import com.fasterxml.jackson.annotation.JsonInclude;
import java.time.OffsetDateTime;
import java.util.List;
import java.util.UUID;

/** What the bank is holding, for showing on screen. */
record BankState(List<PaymentRow> payments, List<ReturnRule> returnRules) {

    /** notifiedAt is missing until the ledger has confirmed the webhook. */
    @JsonInclude(JsonInclude.Include.NON_NULL)
    record PaymentRow(UUID paymentId, String reference, String payee, long amountCents, String status, String reason,
            OffsetDateTime createdAt, OffsetDateTime settleAt, OffsetDateTime notifiedAt) {}

    record ReturnRule(String reference, int remaining) {}
}
