package com.quacktrack.controller;

import com.quacktrack.dto.request.EpisodeProgressRequest;
import com.quacktrack.dto.request.LibraryItemRequest;
import com.quacktrack.dto.request.SeasonEntryRequest;
import com.quacktrack.dto.response.EpisodeProgressEntry;
import com.quacktrack.dto.response.EpisodeProgressItem;
import com.quacktrack.dto.response.EpisodeProgressResponse;
import com.quacktrack.dto.response.FavoriteResponse;
import com.quacktrack.dto.response.LibraryItemResponse;
import com.quacktrack.dto.response.SeasonEntryResponse;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

import java.util.List;

/**
 * Stub endpoints for the user library (watching status, favorite, score, episode progress).
 * Currently echoes inputs without persisting — real persistence will land in a later PR.
 */
@RestController
@RequestMapping("/api/library")
public class LibraryController {

    @GetMapping("/{mediaType}/{tmdbId}")
    public LibraryItemResponse getLibraryItem(
            @PathVariable String mediaType,
            @PathVariable long tmdbId
    ) {
        return new LibraryItemResponse(mediaType, tmdbId, null, false, null, null, 0);
    }

    @PutMapping("/{mediaType}/{tmdbId}")
    public LibraryItemResponse upsertLibraryItem(
            @PathVariable String mediaType,
            @PathVariable long tmdbId,
            @RequestBody LibraryItemRequest request
    ) {
        return new LibraryItemResponse(
                mediaType,
                tmdbId,
                request.status(),
                false,
                request.score(),
                request.startedAt(),
                request.rewatches() == null ? 0 : request.rewatches()
        );
    }

    @DeleteMapping("/{mediaType}/{tmdbId}")
    public ResponseEntity<Void> removeLibraryItem(
            @PathVariable String mediaType,
            @PathVariable long tmdbId
    ) {
        return ResponseEntity.status(HttpStatus.NO_CONTENT).build();
    }

    @PostMapping("/{mediaType}/{tmdbId}/favorite")
    public FavoriteResponse toggleFavorite(
            @PathVariable String mediaType,
            @PathVariable long tmdbId
    ) {
        return new FavoriteResponse(mediaType, tmdbId, true);
    }

    @GetMapping("/{mediaType}/{tmdbId}/episodes")
    public EpisodeProgressResponse getEpisodeProgress(
            @PathVariable String mediaType,
            @PathVariable long tmdbId,
            @RequestParam("season") int season
    ) {
        return new EpisodeProgressResponse(mediaType, tmdbId, season, List.<EpisodeProgressItem>of());
    }

    @PutMapping("/{mediaType}/{tmdbId}/episodes/{seasonNumber}/{episodeNumber}")
    public EpisodeProgressEntry setEpisodeWatched(
            @PathVariable String mediaType,
            @PathVariable long tmdbId,
            @PathVariable int seasonNumber,
            @PathVariable int episodeNumber,
            @RequestBody EpisodeProgressRequest request
    ) {
        return new EpisodeProgressEntry(mediaType, tmdbId, seasonNumber, episodeNumber, request.watched());
    }

    @GetMapping("/{mediaType}/{tmdbId}/seasons/{seasonNumber}")
    public SeasonEntryResponse getSeasonEntry(
            @PathVariable String mediaType,
            @PathVariable long tmdbId,
            @PathVariable int seasonNumber
    ) {
        return new SeasonEntryResponse(
                mediaType,
                tmdbId,
                seasonNumber,
                null,
                null,
                0,
                null,
                false,
                null,
                0
        );
    }

    @PutMapping("/{mediaType}/{tmdbId}/seasons/{seasonNumber}")
    public SeasonEntryResponse upsertSeasonEntry(
            @PathVariable String mediaType,
            @PathVariable long tmdbId,
            @PathVariable int seasonNumber,
            @RequestBody SeasonEntryRequest request
    ) {
        return new SeasonEntryResponse(
                mediaType,
                tmdbId,
                seasonNumber,
                request.status(),
                request.score(),
                0,
                null,
                false,
                null,
                request.rewatches() == null ? 0 : request.rewatches()
        );
    }
}
