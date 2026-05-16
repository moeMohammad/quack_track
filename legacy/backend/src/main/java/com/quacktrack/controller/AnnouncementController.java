package com.quacktrack.controller;

import com.quacktrack.dto.response.AnnouncementResponse;
import com.quacktrack.service.AnnouncementService;
import java.util.List;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api/announcements")
public class AnnouncementController {

    private final AnnouncementService announcementService;

    public AnnouncementController(AnnouncementService announcementService) {
        this.announcementService = announcementService;
    }

    @GetMapping("/active")
    public List<AnnouncementResponse> active(@RequestParam("placement") String placement) {
        return announcementService.active(placement);
    }
}
