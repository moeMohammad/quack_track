package com.quacktrack.controller;

import com.quacktrack.dto.response.EpisodeDetailResponse;
import com.quacktrack.dto.response.MediaDetailResponse;
import com.quacktrack.dto.response.MediaSummaryResponse;
import com.quacktrack.dto.response.PagedResponse;
import com.quacktrack.dto.response.PersonDetailResponse;
import com.quacktrack.dto.response.SearchResultResponse;
import com.quacktrack.dto.response.SeasonEpisodeResponse;
import com.quacktrack.service.CatalogService;
import java.util.List;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api")
public class CatalogController {

    private final CatalogService catalogService;

    public CatalogController(CatalogService catalogService) {
        this.catalogService = catalogService;
    }

    @GetMapping("/search/multi")
    public PagedResponse<SearchResultResponse> searchMulti(
            @RequestParam("q") String query,
            @RequestParam(name = "page", defaultValue = "1") int page
    ) {
        return catalogService.searchMulti(query, page);
    }

    @GetMapping("/media/trending")
    public PagedResponse<MediaSummaryResponse> getTrending(
            @RequestParam(name = "type", defaultValue = "all") String type,
            @RequestParam(name = "window", defaultValue = "week") String window,
            @RequestParam(name = "page", defaultValue = "1") int page
    ) {
        String mediaType = "all".equals(type) ? "movie" : type;
        return catalogService.getTrending(mediaType, window, page);
    }

    @GetMapping("/media/discover")
    public PagedResponse<MediaSummaryResponse> discover(
            @RequestParam("type") String mediaType,
            @RequestParam(name = "sort", defaultValue = "popularity.desc") String sort,
            @RequestParam(name = "genre", required = false) Integer genre,
            @RequestParam(name = "year", required = false) Integer year,
            @RequestParam(name = "page", defaultValue = "1") int page
    ) {
        return catalogService.discover(mediaType, sort, genre, year, page);
    }

    @GetMapping("/media/{mediaType}/{tmdbId}")
    public MediaDetailResponse getMediaDetail(
            @PathVariable String mediaType,
            @PathVariable int tmdbId
    ) {
        return catalogService.getMediaDetail(mediaType, tmdbId);
    }

    @GetMapping("/media/tv/{tmdbId}/specials")
    public MediaDetailResponse getSpecialsDetail(@PathVariable int tmdbId) {
        return catalogService.getSpecialsDetail(tmdbId);
    }

    @GetMapping("/media/{mediaType}/{tmdbId}/episodes")
    public List<SeasonEpisodeResponse> getSeasonEpisodes(
            @PathVariable String mediaType,
            @PathVariable int tmdbId,
            @RequestParam("season") int season
    ) {
        return catalogService.getSeasonEpisodes(mediaType, tmdbId, season);
    }

    @GetMapping("/media/{mediaType}/{tmdbId}/seasons/{seasonNumber}/episodes/{episodeNumber}")
    public EpisodeDetailResponse getSeasonEpisode(
            @PathVariable String mediaType,
            @PathVariable int tmdbId,
            @PathVariable int seasonNumber,
            @PathVariable int episodeNumber
    ) {
        return catalogService.getSeasonEpisode(mediaType, tmdbId, seasonNumber, episodeNumber);
    }

    @GetMapping("/people/{personId}")
    public PersonDetailResponse getPersonDetail(@PathVariable int personId) {
        return catalogService.getPersonDetail(personId);
    }
}
