package com.quacktrack.controller;

import com.quacktrack.dto.response.CsrfTokenResponse;
import com.quacktrack.service.CsrfService;
import jakarta.servlet.http.HttpServletResponse;
import org.springframework.http.HttpHeaders;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api/auth")
public class CsrfController {

    private final CsrfService csrfService;

    public CsrfController(CsrfService csrfService) {
        this.csrfService = csrfService;
    }

    @GetMapping("/csrf")
    public CsrfTokenResponse csrf(HttpServletResponse response) {
        CsrfService.IssuedCsrfToken issued = csrfService.issueToken();
        response.addHeader(HttpHeaders.SET_COOKIE, issued.cookie().toString());
        return new CsrfTokenResponse(csrfService.headerName(), issued.token());
    }
}
