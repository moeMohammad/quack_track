package com.quacktrack.entity.enums;

/** Mirrors PostgreSQL enum {@code public.activity_type}. */
public enum ActivityType {
    post_created,
    followed_user,
    status_changed,
    movie_watched,
    episode_watched,
    movie_rewatched,
    episode_rewatched,
    season_rewatched,
    show_rewatched,
    review_published,
    rated_media,
    favorite_toggled;
}
