package com.quacktrack.controller;

import com.quacktrack.dto.request.AdminReportGroupActionRequest;
import com.quacktrack.dto.request.AdminRoleChangeRequest;
import com.quacktrack.dto.request.AdminUserActionRequest;
import com.quacktrack.dto.request.AnnouncementRequest;
import com.quacktrack.dto.response.AdminAuditLogResponse;
import com.quacktrack.dto.response.AdminReportGroupResponse;
import com.quacktrack.dto.response.AdminStatsResponse;
import com.quacktrack.dto.response.AdminUserDetailResponse;
import com.quacktrack.dto.response.AnnouncementResponse;
import com.quacktrack.dto.response.PagedResponse;
import com.quacktrack.security.SessionPrincipal;
import com.quacktrack.service.AdminService;
import com.quacktrack.service.AnnouncementService;
import jakarta.validation.Valid;
import java.util.List;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.springframework.security.core.Authentication;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PatchMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.server.ResponseStatusException;

@RestController
@RequestMapping("/api/admin")
public class AdminController {

    private final AdminService adminService;
    private final AnnouncementService announcementService;

    public AdminController(AdminService adminService, AnnouncementService announcementService) {
        this.adminService = adminService;
        this.announcementService = announcementService;
    }

    @GetMapping("/stats")
    public AdminStatsResponse stats(
            @RequestParam(value = "period", defaultValue = "lifetime") String period,
            Authentication authentication
    ) {
        requireAdmin(authentication);
        return adminService.stats(period);
    }

    @GetMapping("/report-groups")
    public PagedResponse<AdminReportGroupResponse> reportGroups(
            @RequestParam(value = "status", required = false) String status,
            @RequestParam(value = "targetType", required = false) String targetType,
            @RequestParam(value = "page", defaultValue = "0") int page,
            @RequestParam(value = "size", defaultValue = "20") int size,
            Authentication authentication
    ) {
        requireAdmin(authentication);
        return adminService.reportGroups(status, targetType, page, size);
    }

    @PostMapping("/report-groups/action")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    public void actionReportGroup(
            @Valid @RequestBody AdminReportGroupActionRequest request,
            Authentication authentication
    ) {
        SessionPrincipal principal = requireAdmin(authentication);
        adminService.actionReportGroup(principal.userId(), principal.role(), request);
    }

    @GetMapping("/users/lookup")
    public AdminUserDetailResponse lookupUser(
            @RequestParam("identifier") String identifier,
            Authentication authentication
    ) {
        SessionPrincipal principal = requireAdmin(authentication);
        AdminUserDetailResponse user = adminService.lookupUser(identifier, principal.role());
        if (user == null) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "User not found");
        }
        return user;
    }

    @PostMapping("/users/{userId}/warn")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    public void warnUser(
            @PathVariable UUID userId,
            @Valid @RequestBody AdminUserActionRequest request,
            Authentication authentication
    ) {
        SessionPrincipal principal = requireAdmin(authentication);
        adminService.warnUser(principal.userId(), principal.role(), userId, request.reason());
    }

    @PostMapping("/users/{userId}/suspend")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    public void suspendUser(
            @PathVariable UUID userId,
            @Valid @RequestBody AdminUserActionRequest request,
            Authentication authentication
    ) {
        SessionPrincipal principal = requireAdmin(authentication);
        adminService.suspendUser(
                principal.userId(),
                principal.role(),
                userId,
                request.reason(),
                request.suspendedUntil()
        );
    }

    @PostMapping("/users/{userId}/ban")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    public void banUser(
            @PathVariable UUID userId,
            @Valid @RequestBody AdminUserActionRequest request,
            Authentication authentication
    ) {
        SessionPrincipal principal = requireAdmin(authentication);
        adminService.banUser(principal.userId(), principal.role(), userId, request.reason());
    }

    @PostMapping("/users/{userId}/clear-restriction")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    public void clearRestriction(
            @PathVariable UUID userId,
            @Valid @RequestBody AdminUserActionRequest request,
            Authentication authentication
    ) {
        SessionPrincipal principal = requireAdmin(authentication);
        adminService.clearRestriction(principal.userId(), principal.role(), userId, request.reason());
    }

    @PostMapping("/users/{userId}/anonymize-after-ban")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    public void anonymizeAfterBan(
            @PathVariable UUID userId,
            @Valid @RequestBody AdminUserActionRequest request,
            Authentication authentication
    ) {
        SessionPrincipal principal = requireAdmin(authentication);
        adminService.anonymizeAfterBan(principal.userId(), principal.role(), userId, request.reason());
    }

    @PatchMapping("/users/{userId}/role")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    public void changeRole(
            @PathVariable UUID userId,
            @Valid @RequestBody AdminRoleChangeRequest request,
            Authentication authentication
    ) {
        SessionPrincipal principal = requireOwner(authentication);
        adminService.changeRole(principal.userId(), principal.role(), userId, request.role(), request.reason());
    }

    @GetMapping("/announcements")
    public List<AnnouncementResponse> announcements(Authentication authentication) {
        requireAdmin(authentication);
        return announcementService.listAll();
    }

    @PostMapping("/announcements")
    @ResponseStatus(HttpStatus.CREATED)
    public AnnouncementResponse createAnnouncement(
            @Valid @RequestBody AnnouncementRequest request,
            Authentication authentication
    ) {
        SessionPrincipal principal = requireAdmin(authentication);
        return announcementService.create(principal.userId(), request);
    }

    @PatchMapping("/announcements/{announcementId}")
    public AnnouncementResponse updateAnnouncement(
            @PathVariable UUID announcementId,
            @Valid @RequestBody AnnouncementRequest request,
            Authentication authentication
    ) {
        SessionPrincipal principal = requireAdmin(authentication);
        return announcementService.update(principal.userId(), announcementId, request);
    }

    @PostMapping("/announcements/{announcementId}/publish")
    public AnnouncementResponse publishAnnouncement(
            @PathVariable UUID announcementId,
            Authentication authentication
    ) {
        SessionPrincipal principal = requireAdmin(authentication);
        return announcementService.publish(principal.userId(), announcementId);
    }

    @PostMapping("/announcements/{announcementId}/unpublish")
    public AnnouncementResponse unpublishAnnouncement(
            @PathVariable UUID announcementId,
            Authentication authentication
    ) {
        SessionPrincipal principal = requireAdmin(authentication);
        return announcementService.unpublish(principal.userId(), announcementId);
    }

    @GetMapping("/audit-log")
    public PagedResponse<AdminAuditLogResponse> auditLog(
            @RequestParam(value = "actionType", required = false) String actionType,
            @RequestParam(value = "targetType", required = false) String targetType,
            @RequestParam(value = "page", defaultValue = "0") int page,
            @RequestParam(value = "size", defaultValue = "25") int size,
            Authentication authentication
    ) {
        SessionPrincipal principal = requireAdmin(authentication);
        return adminService.auditLog(principal.role(), actionType, targetType, page, size);
    }

    private SessionPrincipal requireAdmin(Authentication authentication) {
        SessionPrincipal principal = requirePrincipal(authentication);
        if (!"admin".equals(principal.role()) && !"owner".equals(principal.role())) {
            throw new ResponseStatusException(HttpStatus.FORBIDDEN, "Admin role is required");
        }
        return principal;
    }

    private SessionPrincipal requireOwner(Authentication authentication) {
        SessionPrincipal principal = requirePrincipal(authentication);
        if (!"owner".equals(principal.role())) {
            throw new ResponseStatusException(HttpStatus.FORBIDDEN, "Owner role is required");
        }
        return principal;
    }

    private SessionPrincipal requirePrincipal(Authentication authentication) {
        if (authentication != null && authentication.getPrincipal() instanceof SessionPrincipal principal) {
            return principal;
        }
        throw new ResponseStatusException(HttpStatus.UNAUTHORIZED, "Authentication required");
    }
}
