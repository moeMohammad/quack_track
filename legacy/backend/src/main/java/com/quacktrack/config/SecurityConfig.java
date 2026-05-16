package com.quacktrack.config;

import com.quacktrack.security.SessionAuthenticationFilter;
import com.quacktrack.security.ClientIpResolver;
import com.quacktrack.security.CsrfProtectionFilter;
import com.quacktrack.security.InMemoryRateLimiter;
import com.quacktrack.security.RateLimitFilter;
import com.quacktrack.security.SecurityHeadersFilter;
import com.quacktrack.service.CsrfService;
import com.quacktrack.service.SessionService;
import java.nio.charset.StandardCharsets;
import java.time.OffsetDateTime;
import java.util.List;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpMethod;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.security.config.Customizer;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.annotation.web.configurers.AbstractHttpConfigurer;
import org.springframework.security.config.http.SessionCreationPolicy;
import org.springframework.security.crypto.bcrypt.BCryptPasswordEncoder;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.security.web.authentication.UsernamePasswordAuthenticationFilter;
import org.springframework.web.cors.CorsConfiguration;
import org.springframework.web.cors.CorsConfigurationSource;
import org.springframework.web.cors.UrlBasedCorsConfigurationSource;

@Configuration
public class SecurityConfig {

    @Bean
    PasswordEncoder passwordEncoder() {
        return new BCryptPasswordEncoder(12);
    }

    @Bean
    SecurityFilterChain securityFilterChain(
            HttpSecurity http,
            SessionService sessionService,
            AuthProperties authProperties,
            CsrfService csrfService,
            RateLimitProperties rateLimitProperties,
            InMemoryRateLimiter rateLimiter,
            ClientIpResolver clientIpResolver,
            RequestSecurityProperties requestSecurityProperties
    ) throws Exception {
        SessionAuthenticationFilter sessionAuthenticationFilter =
                new SessionAuthenticationFilter(sessionService, authProperties.cookieName());
        RateLimitFilter rateLimitFilter = new RateLimitFilter(rateLimitProperties, rateLimiter, clientIpResolver);
        CsrfProtectionFilter csrfProtectionFilter = new CsrfProtectionFilter(csrfService);
        SecurityHeadersFilter securityHeadersFilter = new SecurityHeadersFilter(requestSecurityProperties);

        http
                .csrf(AbstractHttpConfigurer::disable)
                .cors(Customizer.withDefaults())
                .formLogin(AbstractHttpConfigurer::disable)
                .httpBasic(AbstractHttpConfigurer::disable)
                .exceptionHandling(exceptions -> exceptions.authenticationEntryPoint((request, response, authException) -> {
                    response.setStatus(HttpStatus.UNAUTHORIZED.value());
                    response.setHeader(HttpHeaders.CACHE_CONTROL, "no-cache, no-store, max-age=0, must-revalidate");
                    response.setHeader(HttpHeaders.PRAGMA, "no-cache");
                    response.setDateHeader(HttpHeaders.EXPIRES, 0);
                    response.setContentType(MediaType.APPLICATION_JSON_VALUE);
                    response.setCharacterEncoding(StandardCharsets.UTF_8.name());
                    response.getWriter().write(
                            "{\"status\":401,\"error\":\"Unauthorized\",\"message\":\"Authentication required\",\"timestamp\":\""
                                    + OffsetDateTime.now()
                                    + "\"}"
                    );
                }))
                .sessionManagement(session -> session.sessionCreationPolicy(SessionCreationPolicy.STATELESS))
                .addFilterBefore(sessionAuthenticationFilter, UsernamePasswordAuthenticationFilter.class)
                .addFilterAfter(rateLimitFilter, SessionAuthenticationFilter.class)
                .addFilterAfter(csrfProtectionFilter, RateLimitFilter.class)
                .addFilterAfter(securityHeadersFilter, CsrfProtectionFilter.class)
                .authorizeHttpRequests(auth -> auth
                        .requestMatchers(
                                "/api/auth/csrf",
                                "/api/auth/register",
                                "/api/auth/login",
                                "/api/auth/forgot-password",
                                "/api/auth/reset-password",
                                "/api/auth/verify-email"
                        ).permitAll()
                        .requestMatchers(HttpMethod.GET, "/api/search/**", "/api/media/**", "/api/people/**").permitAll()
                        .requestMatchers(HttpMethod.GET, "/api/seo/render").permitAll()
                        .requestMatchers(HttpMethod.PUT, "/api/media/*/*/reviews").authenticated()
                        .requestMatchers(HttpMethod.GET, "/api/reviews/**").permitAll()
                        .requestMatchers("/api/reviews/**").authenticated()
                        .requestMatchers(HttpMethod.GET, "/api/announcements/active").permitAll()
                        .requestMatchers("/api/admin/**").authenticated()
                        .requestMatchers(HttpMethod.GET, "/api/feed").permitAll()
                        .requestMatchers(HttpMethod.POST, "/api/feed").authenticated()
                        .requestMatchers(HttpMethod.GET, "/api/posts/**").permitAll()
                        .requestMatchers("/api/posts/**").authenticated()
                        .requestMatchers("/api/notifications/**").authenticated()
                        .requestMatchers("/api/reports").authenticated()
                        .requestMatchers("/api/recommendations/**").authenticated()
                        .requestMatchers("/api/collections/**").authenticated()
                        .requestMatchers("/api/auth/me", "/api/auth/logout", "/api/auth/resend-verification-email").authenticated()
                        .requestMatchers("/api/profile-media/**").authenticated()
                        .requestMatchers("/api/library/**").authenticated()
                        .requestMatchers(
                                HttpMethod.GET,
                                "/api/users",
                                "/api/users/*",
                                "/api/users/*/collections",
                                "/api/users/*/collections/*",
                                "/api/users/*/reviews",
                                "/api/users/*/library",
                                "/api/users/*/following",
                                "/api/users/*/followers"
                        ).permitAll()
                        .requestMatchers("/api/users/**").authenticated()
                        .requestMatchers("/api/**").denyAll()
                        .anyRequest().permitAll()
                )
                .headers(headers -> headers
                        .frameOptions(Customizer.withDefaults())
                        .cacheControl(cache -> cache.disable()));
        return http.build();
    }

    @Bean
    CorsConfigurationSource corsConfigurationSource(CorsProperties corsProperties) {
        CorsConfiguration configuration = new CorsConfiguration();
        configuration.setAllowedOrigins(corsProperties.allowedOrigins());
        configuration.setAllowedMethods(List.of("GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"));
        configuration.setAllowedHeaders(List.of(
                "Accept",
                "Authorization",
                "Content-Type",
                "X-XSRF-TOKEN"
        ));
        configuration.setAllowCredentials(true);
        configuration.setMaxAge(3600L);

        UrlBasedCorsConfigurationSource source = new UrlBasedCorsConfigurationSource();
        source.registerCorsConfiguration("/api/**", configuration);
        return source;
    }
}
