# Release-Gated Reviews and Ratings Design

## Summary

Users cannot create or update reviews or ratings for movies, shows, or seasons before the reviewed target has released. The backend is the source of truth for enforcement, and the frontend mirrors the same rules by disabling obvious write controls.

## Release Rules

- Movies can be reviewed and rated only on or after their TMDB `release_date`.
- Shows can be reviewed and rated once their TMDB `first_air_date` is on or before today, even if the show is still airing.
- Seasons can be reviewed and rated once the first episode in that season has aired. Use the season `air_date` when available, and fall back to the season episode list when the season date is absent.
- Missing release or air dates block writes because the target has not yet been confirmably released.
- Existing reviews and ratings remain visible. This change only blocks review and rating writes.

## Backend Design

`ReviewService.upsertReview` validates release eligibility after parsing the review target and before resolving or creating local media rows. Media-level reviews use TMDB detail metadata. Season reviews use the selected season metadata and episode fallback.

`LibraryService.upsertLibraryItem` validates score writes for movie and show ratings. Movie score writes require the movie release date to be on or before today. TV score writes require the show premiere date to be on or before today.

`LibraryService.upsertSeasonEntry` validates season score writes with the same season-first-episode rule as season reviews.

The backend returns `400 Bad Request` with user-readable messages for blocked writes.

## Frontend Design

`MediaDetailResponse` exposes the relevant media release date to the frontend. The TypeScript media detail model also includes season `airDate`.

`MediaPage` computes whether the current media and selected season are reviewable/rateable. It disables movie/show score controls, season score controls, and `ReviewSection` composers when the target has not released. The review list stays visible.

`ReviewSection` accepts an optional disabled reason. When provided, logged-in users see a compact unavailable state instead of the composer; logged-out users still see the login prompt.

## Testing

Backend unit tests cover blocked and allowed movie, show, and season writes for reviews and ratings. Frontend tests cover hidden/disabled composer behavior and disabled score controls for unreleased targets.
