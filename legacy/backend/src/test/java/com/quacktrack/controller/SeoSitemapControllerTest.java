package com.quacktrack.controller;

import static org.hamcrest.Matchers.containsString;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.content;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.header;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import com.quacktrack.config.SeoProperties;
import com.quacktrack.entity.enums.MediaKind;
import com.quacktrack.service.SeoSitemapService;
import org.junit.jupiter.api.Test;
import org.springframework.http.MediaType;
import org.springframework.test.web.servlet.MockMvc;
import org.springframework.test.web.servlet.setup.MockMvcBuilders;

class SeoSitemapControllerTest {

    @Test
    void robotsTxtReturnsCrawlRulesWithPublicCacheHeader() throws Exception {
        SeoSitemapService sitemapService = mock(SeoSitemapService.class);
        when(sitemapService.robotsTxt()).thenReturn("""
                User-agent: *
                Allow: /
                Disallow: /settings/
                Disallow: /api/
                Disallow: /private/
                Disallow: /search?*
                Sitemap: https://quacktrack.test/sitemap_index.xml
                """);
        MockMvc mockMvc = MockMvcBuilders.standaloneSetup(
                new SeoSitemapController(sitemapService, new SeoProperties("https://quacktrack.test", 5000, 3600))
        ).build();

        mockMvc.perform(get("/robots.txt"))
                .andExpect(status().isOk())
                .andExpect(content().contentTypeCompatibleWith(MediaType.TEXT_PLAIN))
                .andExpect(header().string("Cache-Control", containsString("max-age=3600")))
                .andExpect(content().string(containsString("Allow: /")))
                .andExpect(content().string(containsString("Disallow: /settings/")))
                .andExpect(content().string(containsString("Disallow: /api/")))
                .andExpect(content().string(containsString("Disallow: /private/")))
                .andExpect(content().string(containsString("Disallow: /search?*")))
                .andExpect(content().string(containsString("Sitemap: https://quacktrack.test/sitemap_index.xml")));
    }

    @Test
    void sitemapIndexReturnsXml() throws Exception {
        SeoSitemapService sitemapService = mock(SeoSitemapService.class);
        when(sitemapService.sitemapIndex()).thenReturn("""
                <?xml version="1.0" encoding="UTF-8"?>
                <sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
                <sitemap><loc>https://quacktrack.test/sitemap_movies_1.xml</loc></sitemap>
                </sitemapindex>
                """);
        MockMvc mockMvc = MockMvcBuilders.standaloneSetup(
                new SeoSitemapController(sitemapService, new SeoProperties("https://quacktrack.test", 5000, 3600))
        ).build();

        mockMvc.perform(get("/sitemap_index.xml"))
                .andExpect(status().isOk())
                .andExpect(content().contentTypeCompatibleWith(MediaType.APPLICATION_XML))
                .andExpect(content().string(containsString("<sitemapindex")))
                .andExpect(content().string(containsString("sitemap_movies_1.xml")));
    }

    @Test
    void paginatedMediaSitemapRoutesToRequestedPage() throws Exception {
        SeoSitemapService sitemapService = mock(SeoSitemapService.class);
        when(sitemapService.mediaSitemap(MediaKind.movie, 2)).thenReturn("""
                <?xml version="1.0" encoding="UTF-8"?>
                <urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
                <url><loc>https://quacktrack.test/movie/202-northwind</loc></url>
                </urlset>
                """);
        MockMvc mockMvc = MockMvcBuilders.standaloneSetup(
                new SeoSitemapController(sitemapService, new SeoProperties("https://quacktrack.test", 5000, 3600))
        ).build();

        mockMvc.perform(get("/sitemap_movies_2.xml"))
                .andExpect(status().isOk())
                .andExpect(content().contentTypeCompatibleWith(MediaType.APPLICATION_XML))
                .andExpect(content().string(containsString("/movie/202-northwind")));
    }

    @Test
    void paginatedUserSitemapRoutesToRequestedPage() throws Exception {
        SeoSitemapService sitemapService = mock(SeoSitemapService.class);
        when(sitemapService.userSitemap(3)).thenReturn("""
                <?xml version="1.0" encoding="UTF-8"?>
                <urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
                <url><loc>https://quacktrack.test/user/Duck%20Fan</loc></url>
                </urlset>
                """);
        MockMvc mockMvc = MockMvcBuilders.standaloneSetup(
                new SeoSitemapController(sitemapService, new SeoProperties("https://quacktrack.test", 5000, 3600))
        ).build();

        mockMvc.perform(get("/sitemap_users_3.xml"))
                .andExpect(status().isOk())
                .andExpect(content().contentTypeCompatibleWith(MediaType.APPLICATION_XML))
                .andExpect(content().string(containsString("/user/Duck%20Fan")));
    }
}
