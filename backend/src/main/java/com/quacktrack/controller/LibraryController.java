package com.quacktrack.controller;

import com.quacktrack.dto.request.EpisodeProgressRequest;
import com.quacktrack.dto.request.EpisodeProgressBatchRequest;
import com.quacktrack.dto.request.LibraryItemRequest;
import com.quacktrack.dto.request.SeasonEntryRequest;
import com.quacktrack.dto.response.AiringSoonResponse;
import com.quacktrack.dto.response.EpisodeProgressBatchResponse;
import com.quacktrack.dto.response.EpisodeProgressEntry;
import com.quacktrack.dto.response.EpisodeProgressResponse;
import com.quacktrack.dto.response.FavoriteResponse;
import com.quacktrack.dto.response.LibraryItemResponse;
import com.quacktrack.dto.response.NextEpisodeInfoResponse;
import com.quacktrack.dto.response.RewatchEpisodeProgressBatchResponse;
import com.quacktrack.dto.response.RewatchEpisodeProgressEntry;
import com.quacktrack.dto.response.RewatchPassResponse;
import com.quacktrack.dto.response.RewatchProgressResponse;
import com.quacktrack.dto.response.SeasonEntryResponse;
import java.util.List;
import com.quacktrack.security.SessionPrincipal;
import com.quacktrack.service.LibraryService;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.security.core.Authentication;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.server.ResponseStatusException;

@RestController
@RequestMapping("/api/library")
public class LibraryController {

    private final LibraryService libraryService;

    public LibraryController(LibraryService libraryService) {
        this.libraryService = libraryService;
    }

    @GetMapping("/{mediaType}/{tmdbId}")
    public LibraryItemResponse getLibraryItem(
            @PathVariable String mediaType,
            @PathVariable long tmdbId,
            @RequestParam(value = "variant", defaultValue = "main") String variant,
            Authentication authentication
    ) {
        return libraryService.getLibraryItem(requireUserId(authentication), mediaType, tmdbId, variant);
    }

    @PutMapping("/{mediaType}/{tmdbId}")
    public LibraryItemResponse upsertLibraryItem(
            @PathVariable String mediaType,
            @PathVariable long tmdbId,
            @RequestParam(value = "variant", defaultValue = "main") String variant,
            @RequestBody LibraryItemRequest request,
            Authentication authentication
    ) {
        return libraryService.upsertLibraryItem(requireUserId(authentication), mediaType, tmdbId, request, variant);
    }

    @DeleteMapping("/{mediaType}/{tmdbId}")
    public ResponseEntity<Void> removeLibraryItem(
            @PathVariable String mediaType,
            @PathVariable long tmdbId,
            @RequestParam(value = "variant", defaultValue = "main") String variant,
            Authentication authentication
    ) {
        libraryService.deleteLibraryItem(requireUserId(authentication), mediaType, tmdbId, variant);
        return ResponseEntity.status(HttpStatus.NO_CONTENT).build();
    }

    @PostMapping("/{mediaType}/{tmdbId}/favorite")
    public FavoriteResponse toggleFavorite(
            @PathVariable String mediaType,
            @PathVariable long tmdbId,
            @RequestParam(value = "variant", defaultValue = "main") String variant,
            Authentication authentication
    ) {
        return libraryService.toggleFavorite(requireUserId(authentication), mediaType, tmdbId, variant);
    }

    @PostMapping("/{mediaType}/{tmdbId}/rewatches")
    public RewatchPassResponse logMovieRewatch(
            @PathVariable String mediaType,
            @PathVariable long tmdbId,
            Authentication authentication
    ) {
        return libraryService.logMovieRewatch(requireUserId(authentication), mediaType, tmdbId);
    }

    @PostMapping("/{mediaType}/{tmdbId}/mark-next-episode")
    public ResponseEntity<EpisodeProgressEntry> markNextEpisode(
            @PathVariable String mediaType,
            @PathVariable long tmdbId,
            @RequestParam(value = "variant", defaultValue = "main") String variant,
            Authentication authentication
    ) {
        return libraryService.markNextEpisode(requireUserId(authentication), mediaType, tmdbId, variant)
                .map(ResponseEntity::ok)
                .orElseGet(() -> ResponseEntity.status(HttpStatus.NO_CONTENT).build());
    }

    @GetMapping("/airing-soon")
    public List<AiringSoonResponse> airingSoon(Authentication authentication) {
        return libraryService.airingSoon(requireUserId(authentication));
    }

    @GetMapping("/{mediaType}/{tmdbId}/next-episode")
    public NextEpisodeInfoResponse peekNextEpisode(
            @PathVariable String mediaType,
            @PathVariable long tmdbId,
            @RequestParam(value = "variant", defaultValue = "main") String variant,
            Authentication authentication
    ) {
        return libraryService.peekNextEpisode(requireUserId(authentication), mediaType, tmdbId, variant);
    }

    @GetMapping("/{mediaType}/{tmdbId}/episodes")
    public EpisodeProgressResponse getEpisodeProgress(
            @PathVariable String mediaType,
            @PathVariable long tmdbId,
            @RequestParam("season") int season,
            @RequestParam(value = "variant", defaultValue = "main") String variant,
            Authentication authentication
    ) {
        return libraryService.getEpisodeProgress(
                requireUserId(authentication), mediaType, tmdbId, season, variant);
    }

    @PutMapping("/{mediaType}/{tmdbId}/episodes/{seasonNumber}/{episodeNumber}")
    public EpisodeProgressEntry setEpisodeWatched(
            @PathVariable String mediaType,
            @PathVariable long tmdbId,
            @PathVariable int seasonNumber,
            @PathVariable int episodeNumber,
            @RequestParam(value = "variant", defaultValue = "main") String variant,
            @RequestBody EpisodeProgressRequest request,
            Authentication authentication
    ) {
        return libraryService.setEpisodeWatched(
                requireUserId(authentication), mediaType, tmdbId, seasonNumber, episodeNumber, request, variant);
    }

    @PutMapping("/{mediaType}/{tmdbId}/episodes/{seasonNumber}")
    public EpisodeProgressBatchResponse setEpisodeWatchedBatch(
            @PathVariable String mediaType,
            @PathVariable long tmdbId,
            @PathVariable int seasonNumber,
            @RequestParam(value = "variant", defaultValue = "main") String variant,
            @RequestBody EpisodeProgressBatchRequest request,
            Authentication authentication
    ) {
        return libraryService.setEpisodeWatchedBatch(
                requireUserId(authentication), mediaType, tmdbId, seasonNumber, request, variant);
    }

    @GetMapping("/{mediaType}/{tmdbId}/seasons/{seasonNumber}")
    public SeasonEntryResponse getSeasonEntry(
            @PathVariable String mediaType,
            @PathVariable long tmdbId,
            @PathVariable int seasonNumber,
            @RequestParam(value = "variant", defaultValue = "main") String variant,
            Authentication authentication
    ) {
        return libraryService.getSeasonEntry(
                requireUserId(authentication), mediaType, tmdbId, seasonNumber, variant);
    }

    @PutMapping("/{mediaType}/{tmdbId}/seasons/{seasonNumber}")
    public SeasonEntryResponse upsertSeasonEntry(
            @PathVariable String mediaType,
            @PathVariable long tmdbId,
            @PathVariable int seasonNumber,
            @RequestParam(value = "variant", defaultValue = "main") String variant,
            @RequestBody SeasonEntryRequest request,
            Authentication authentication
    ) {
        return libraryService.upsertSeasonEntry(
                requireUserId(authentication), mediaType, tmdbId, seasonNumber, request, variant);
    }

    @GetMapping("/{mediaType}/{tmdbId}/seasons/{seasonNumber}/rewatch")
    public RewatchProgressResponse getSeasonRewatch(
            @PathVariable String mediaType,
            @PathVariable long tmdbId,
            @PathVariable int seasonNumber,
            @RequestParam(value = "variant", defaultValue = "main") String variant,
            Authentication authentication
    ) {
        return libraryService.getSeasonRewatch(
                requireUserId(authentication), mediaType, tmdbId, seasonNumber, variant);
    }

    @PostMapping("/{mediaType}/{tmdbId}/seasons/{seasonNumber}/rewatch/start")
    public RewatchProgressResponse startSeasonRewatch(
            @PathVariable String mediaType,
            @PathVariable long tmdbId,
            @PathVariable int seasonNumber,
            @RequestParam(value = "variant", defaultValue = "main") String variant,
            Authentication authentication
    ) {
        return libraryService.startSeasonRewatch(
                requireUserId(authentication), mediaType, tmdbId, seasonNumber, variant);
    }

    @PutMapping("/{mediaType}/{tmdbId}/seasons/{seasonNumber}/rewatch/episodes/{episodeNumber}")
    public RewatchEpisodeProgressEntry setRewatchEpisodeWatched(
            @PathVariable String mediaType,
            @PathVariable long tmdbId,
            @PathVariable int seasonNumber,
            @PathVariable int episodeNumber,
            @RequestParam(value = "variant", defaultValue = "main") String variant,
            @RequestBody EpisodeProgressRequest request,
            Authentication authentication
    ) {
        return libraryService.setRewatchEpisodeWatched(
                requireUserId(authentication), mediaType, tmdbId, seasonNumber, episodeNumber, request, variant);
    }

    @PutMapping("/{mediaType}/{tmdbId}/seasons/{seasonNumber}/rewatch/episodes")
    public RewatchEpisodeProgressBatchResponse setRewatchEpisodeWatchedBatch(
            @PathVariable String mediaType,
            @PathVariable long tmdbId,
            @PathVariable int seasonNumber,
            @RequestParam(value = "variant", defaultValue = "main") String variant,
            @RequestBody EpisodeProgressBatchRequest request,
            Authentication authentication
    ) {
        return libraryService.setRewatchEpisodeWatchedBatch(
                requireUserId(authentication), mediaType, tmdbId, seasonNumber, request, variant);
    }

    private UUID requireUserId(Authentication authentication) {
        if (authentication == null || !(authentication.getPrincipal() instanceof SessionPrincipal principal)) {
            throw new ResponseStatusException(HttpStatus.UNAUTHORIZED, "Authentication required");
        }
        return principal.userId();
    }
}
