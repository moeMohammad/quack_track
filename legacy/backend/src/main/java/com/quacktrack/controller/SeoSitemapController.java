package com.quacktrack.controller;

import com.quacktrack.config.SeoProperties;
import com.quacktrack.entity.enums.MediaKind;
import com.quacktrack.service.SeoSitemapService;
import java.time.Duration;
import org.springframework.http.CacheControl;
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RestController;

@RestController
public class SeoSitemapController {

    private final SeoSitemapService sitemapService;
    private final SeoProperties seoProperties;

    public SeoSitemapController(SeoSitemapService sitemapService, SeoProperties seoProperties) {
        this.sitemapService = sitemapService;
        this.seoProperties = seoProperties;
    }

    @GetMapping(value = "/robots.txt", produces = MediaType.TEXT_PLAIN_VALUE)
    public ResponseEntity<String> robotsTxt() {
        return text(sitemapService.robotsTxt());
    }

    @GetMapping(value = "/sitemap_index.xml", produces = MediaType.APPLICATION_XML_VALUE)
    public ResponseEntity<String> sitemapIndex() {
        return xml(sitemapService.sitemapIndex());
    }

    @GetMapping(value = "/sitemap_movies_{page}.xml", produces = MediaType.APPLICATION_XML_VALUE)
    public ResponseEntity<String> movieSitemap(@PathVariable int page) {
        return xml(sitemapService.mediaSitemap(MediaKind.movie, page));
    }

    @GetMapping(value = "/sitemap_tv_{page}.xml", produces = MediaType.APPLICATION_XML_VALUE)
    public ResponseEntity<String> tvSitemap(@PathVariable int page) {
        return xml(sitemapService.mediaSitemap(MediaKind.tv, page));
    }

    @GetMapping(value = "/sitemap_users_{page}.xml", produces = MediaType.APPLICATION_XML_VALUE)
    public ResponseEntity<String> userSitemap(@PathVariable int page) {
        return xml(sitemapService.userSitemap(page));
    }

    private ResponseEntity<String> text(String body) {
        return ResponseEntity.ok()
                .cacheControl(cacheControl())
                .contentType(MediaType.TEXT_PLAIN)
                .body(body);
    }

    private ResponseEntity<String> xml(String body) {
        return ResponseEntity.ok()
                .cacheControl(cacheControl())
                .contentType(MediaType.APPLICATION_XML)
                .body(body);
    }

    private CacheControl cacheControl() {
        return CacheControl.maxAge(Duration.ofSeconds(seoProperties.cacheSeconds())).cachePublic();
    }
}
