package com.quacktrack.controller;

import static org.mockito.Mockito.when;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import com.quacktrack.dto.response.SeoRenderResponse;
import com.quacktrack.dto.response.SeoSnapshotResponse;
import com.quacktrack.service.SeoService;
import java.util.List;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.webmvc.test.autoconfigure.AutoConfigureMockMvc;
import org.springframework.test.context.bean.override.mockito.MockitoBean;
import org.springframework.test.web.servlet.MockMvc;

@SpringBootTest
@AutoConfigureMockMvc
class SeoSecurityIntegrationTest {

    @Autowired
    private MockMvc mockMvc;

    @MockitoBean
    private SeoService seoService;

    @Test
    void renderEndpointIsPublicForSeoWorker() throws Exception {
        when(seoService.renderForPath("/media/movie/101")).thenReturn(new SeoRenderResponse(
                "The Quiet Hour - Cast, Reviews & Watchlist | QuackTrack",
                "Track The Quiet Hour on QuackTrack.",
                "/movie/101-the-quiet-hour",
                "index,follow",
                null,
                List.of(),
                new SeoSnapshotResponse(
                        "media",
                        "Movie",
                        "The Quiet Hour",
                        "Track The Quiet Hour on QuackTrack.",
                        null,
                        null,
                        List.of(),
                        List.of()
                )
        ));

        mockMvc.perform(get("/api/seo/render").param("path", "/media/movie/101"))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.title").value("The Quiet Hour - Cast, Reviews & Watchlist | QuackTrack"));
    }
}
