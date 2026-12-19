package dev.minimos.bank;

import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.http.HttpStatus;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.server.ResponseStatusException;

/** Test and demo only. When the setting is off the routes do not exist, as in ledger-api. */
@RestController
@ConditionalOnProperty("bank.admin-api-enabled")
class AdminController {

    record ReturnRule(int count) {}

    private final PaymentStore store;

    AdminController(PaymentStore store) {
        this.store = store;
    }

    @GetMapping("/v1/admin/state")
    BankState state() {
        return store.state();
    }

    /** The next {@code count} payments for this client will be returned instead of settled. */
    @PutMapping("/v1/admin/returns/{reference}")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    void returnNext(@PathVariable String reference, @RequestBody ReturnRule rule) {
        if (rule.count() < 0) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "count must not be negative");
        }
        store.returnNext(reference, rule.count());
    }
}
