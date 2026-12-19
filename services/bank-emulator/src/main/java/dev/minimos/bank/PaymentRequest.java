package dev.minimos.bank;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Positive;
import java.util.UUID;

record PaymentRequest(
        @NotNull UUID paymentId,
        @NotBlank String reference,
        @NotBlank String payee,
        @Positive long amountCents) {}
