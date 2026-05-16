package com.quacktrack.config;

import static org.junit.jupiter.api.Assertions.assertEquals;

import java.io.InputStream;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Properties;
import org.junit.jupiter.api.Test;
import org.springframework.core.env.MutablePropertySources;
import org.springframework.core.env.PropertiesPropertySource;
import org.springframework.core.env.PropertySourcesPropertyResolver;

class ApplicationPropertiesTest {

    @Test
    void resolvesDatasourceSettingsFromDotenvStyleKeys() throws Exception {
        Properties applicationProperties = new Properties();
        try (InputStream inputStream = Files.newInputStream(Path.of("src/main/resources/application.properties"))) {
            applicationProperties.load(inputStream);
        }

        Properties dotenvProperties = new Properties();
        dotenvProperties.setProperty("SPRING_DATASOURCE_URL", "jdbc:h2:mem:dotenv;MODE=PostgreSQL;DB_CLOSE_DELAY=-1");
        dotenvProperties.setProperty("SPRING_DATASOURCE_USERNAME", "sa");
        dotenvProperties.setProperty("SPRING_DATASOURCE_PASSWORD", "");
        dotenvProperties.setProperty("SERVER_PORT", "9090");
        dotenvProperties.setProperty("PROFILE_MEDIA_R2_BUCKET", "quack-track-media");
        dotenvProperties.setProperty("PROFILE_MEDIA_PUBLIC_BASE_URL", "https://cdn.quacktrack.test");
        dotenvProperties.setProperty("PROFILE_MEDIA_UPLOAD_EXPIRY_SECONDS", "600");
        dotenvProperties.setProperty("APP_PASSWORD_RESET_FRONTEND_BASE_URL", "https://app.quacktrack.test");
        dotenvProperties.setProperty("APP_PASSWORD_RESET_TOKEN_MINUTES", "45");
        dotenvProperties.setProperty("RESEND_API_KEY", "re_test");
        dotenvProperties.setProperty("RESEND_FROM_EMAIL", "QuackTrack <noreply@quacktrack.test>");

        MutablePropertySources propertySources = new MutablePropertySources();
        propertySources.addFirst(new PropertiesPropertySource("dotenv", dotenvProperties));
        propertySources.addLast(new PropertiesPropertySource("application", applicationProperties));

        PropertySourcesPropertyResolver resolver = new PropertySourcesPropertyResolver(propertySources);

        assertEquals("jdbc:h2:mem:dotenv;MODE=PostgreSQL;DB_CLOSE_DELAY=-1", resolver.getProperty("spring.datasource.url"));
        assertEquals("sa", resolver.getProperty("spring.datasource.username"));
        assertEquals("", resolver.getProperty("spring.datasource.password"));
        assertEquals("9090", resolver.getProperty("server.port"));
        assertEquals("quack-track-media", resolver.getProperty("app.profile-media.r2.bucket"));
        assertEquals("https://cdn.quacktrack.test", resolver.getProperty("app.profile-media.public-base-url"));
        assertEquals("600", resolver.getProperty("app.profile-media.upload-expiry-seconds"));
        assertEquals("https://app.quacktrack.test", resolver.getProperty("app.password-reset.frontend-base-url"));
        assertEquals("45", resolver.getProperty("app.password-reset.token-minutes"));
        assertEquals("re_test", resolver.getProperty("resend.api-key"));
        assertEquals("QuackTrack <noreply@quacktrack.test>", resolver.getProperty("resend.from-email"));
    }
}
