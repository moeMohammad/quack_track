package com.quacktrack;

import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.boot.context.properties.ConfigurationPropertiesScan;

@SpringBootApplication
@ConfigurationPropertiesScan
public class QuackTrackApplication {

	public static void main(String[] args) {
		SpringApplication.run(QuackTrackApplication.class, args);
	}

}
