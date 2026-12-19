package dev.minimos.bank;

import static org.assertj.core.api.Assertions.assertThat;

import org.junit.jupiter.api.Test;
import org.springframework.boot.test.context.runner.ApplicationContextRunner;

class AdminControllerTest {

    private final ApplicationContextRunner context = new ApplicationContextRunner()
            .withBean(PaymentStore.class, () -> new PaymentStore(null, null))
            .withUserConfiguration(AdminController.class);

    @Test
    void existsOnlyWhenTheSettingIsOn() {
        context.run(c -> assertThat(c).doesNotHaveBean(AdminController.class));
        context.withPropertyValues("bank.admin-api-enabled=false")
                .run(c -> assertThat(c).doesNotHaveBean(AdminController.class));
        context.withPropertyValues("bank.admin-api-enabled=true")
                .run(c -> assertThat(c).hasSingleBean(AdminController.class));
    }
}
