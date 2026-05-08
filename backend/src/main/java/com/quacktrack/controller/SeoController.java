package com.quacktrack.controller;

import com.quacktrack.dto.response.SeoRenderResponse;
import com.quacktrack.service.SeoService;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api/seo")
public class SeoController {

    private final SeoService seoService;

    public SeoController(SeoService seoService) {
        this.seoService = seoService;
    }

    @GetMapping("/render")
    public SeoRenderResponse render(@RequestParam("path") String path) {
        return seoService.renderForPath(path);
    }
}
