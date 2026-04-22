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
    }
}
