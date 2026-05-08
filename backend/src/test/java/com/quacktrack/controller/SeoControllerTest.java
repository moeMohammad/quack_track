package com.quacktrack.controller;

import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import com.quacktrack.dto.response.SeoRenderResponse;
import com.quacktrack.dto.response.SeoSnapshotLinkResponse;
import com.quacktrack.dto.response.SeoSnapshotResponse;
import com.quacktrack.service.SeoService;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Test;
import org.springframework.test.web.servlet.MockMvc;
import org.springframework.test.web.servlet.setup.MockMvcBuilders;

class SeoControllerTest {

    @Test
    void renderEndpointReturnsSeoPayloadForCrawlerWorker() throws Exception {
        SeoService seoService = mock(SeoService.class);
        when(seoService.renderForPath("/media/movie/101")).thenReturn(new SeoRenderResponse(
                "The Quiet Hour - Cast, Reviews & Watchlist | QuackTrack",
                "Track The Quiet Hour on QuackTrack.",
                "/movie/101-the-quiet-hour",
                "/movie/101-the-quiet-hour",
                "index,follow",
                "https://image.tmdb.org/t/p/w500/quiet.jpg",
                List.of(Map.of("@context", "https://schema.org", "@type", "Movie", "name", "The Quiet Hour")),
                new SeoSnapshotResponse(
                        "media",
                        "Movie",
                        "The Quiet Hour",
                        "Track The Quiet Hour on QuackTrack.",
                        "https://image.tmdb.org/t/p/w500/quiet.jpg",
                        "The Quiet Hour Movie Poster",
                        List.of("Drama"),
                        List.of(new SeoSnapshotLinkResponse("Browse movies", "/browse"))
                )
        ));
        MockMvc mockMvc = MockMvcBuilders.standaloneSetup(new SeoController(seoService)).build();

        mockMvc.perform(get("/api/seo/render").param("path", "/media/movie/101"))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.title").value("The Quiet Hour - Cast, Reviews & Watchlist | QuackTrack"))
                .andExpect(jsonPath("$.canonicalPath").value("/movie/101-the-quiet-hour"))
                .andExpect(jsonPath("$.redirectPath").value("/movie/101-the-quiet-hour"))
                .andExpect(jsonPath("$.structuredData[0].@type").value("Movie"))
                .andExpect(jsonPath("$.snapshot.title").value("The Quiet Hour"));
    }
}
