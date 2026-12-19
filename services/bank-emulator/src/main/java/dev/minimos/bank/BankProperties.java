package dev.minimos.bank;

import java.time.Duration;
import org.springframework.boot.context.properties.ConfigurationProperties;

@ConfigurationProperties("bank")
record BankProperties(String ledgerUrl, Duration settleDelay, boolean adminApiEnabled) {}
