package dev.minimos.bank;

import jakarta.validation.Valid;
import java.util.Map;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.http.converter.HttpMessageNotReadableException;
import org.springframework.web.bind.MethodArgumentNotValidException;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.method.annotation.MethodArgumentTypeMismatchException;

@RestController
@RequestMapping("/v1/payments")
class PaymentController {

    private final PaymentStore store;

    PaymentController(PaymentStore store) {
        this.store = store;
    }

    /** 202 for a new payment, 200 for a repeat, 422 if the ID was used for a different payment. */
    @PostMapping
    ResponseEntity<?> pay(@Valid @RequestBody PaymentRequest request) {
        boolean created = store.insert(request);
        Payment payment = store.find(request.paymentId()).orElseThrow();
        if (!payment.matches(request)) {
            return error(HttpStatus.UNPROCESSABLE_CONTENT, "payment_id_reused",
                    "payment_id was already used for a different payment");
        }
        return ResponseEntity.status(created ? HttpStatus.ACCEPTED : HttpStatus.OK).body(payment);
    }

    @GetMapping("/{paymentId}")
    ResponseEntity<?> get(@PathVariable UUID paymentId) {
        return store.find(paymentId)
                .<ResponseEntity<?>>map(ResponseEntity::ok)
                .orElseGet(() -> error(HttpStatus.NOT_FOUND, "payment_not_found", "no such payment"));
    }

    @ExceptionHandler({MethodArgumentNotValidException.class, HttpMessageNotReadableException.class,
            MethodArgumentTypeMismatchException.class})
    ResponseEntity<?> badRequest() {
        return error(HttpStatus.BAD_REQUEST, "invalid_request",
                "payment_id (UUID), reference, payee and a positive whole amount_cents are required");
    }

    /** Same error shape as ledger-api. */
    private static ResponseEntity<Map<String, String>> error(HttpStatus status, String code, String message) {
        return ResponseEntity.status(status).body(Map.of("error", code, "message", message));
    }
}
