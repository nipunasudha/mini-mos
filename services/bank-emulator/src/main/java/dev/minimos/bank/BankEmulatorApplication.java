package dev.minimos.bank;

import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.boot.context.properties.ConfigurationPropertiesScan;
import org.springframework.scheduling.annotation.EnableScheduling;

/** Plays the outside bank: accepts payments at once, then reports the result later. */
@SpringBootApplication
@ConfigurationPropertiesScan
@EnableScheduling
public class BankEmulatorApplication {

    public static void main(String[] args) {
        SpringApplication.run(BankEmulatorApplication.class, args);
    }
}
