package com.quacktrack.entity;

import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.GeneratedValue;
import jakarta.persistence.Id;
import jakarta.persistence.PrePersist;
import jakarta.persistence.PreUpdate;
import jakarta.persistence.Table;
import java.time.OffsetDateTime;
import java.util.UUID;
import org.hibernate.annotations.UuidGenerator;

@Entity
@Table(name = "rewatch_episode_progress", schema = "public")
public class RewatchEpisodeProgressEntity {

    @Id
    @GeneratedValue
    @UuidGenerator
    private UUID id;

    @Column(name = "rewatch_pass_id", nullable = false)
    private UUID rewatchPassId;

    @Column(name = "season_number", nullable = false)
    private int seasonNumber;

    @Column(name = "episode_number", nullable = false)
    private int episodeNumber;

    @Column(nullable = false)
    private boolean watched;

    @Column(name = "watched_at")
    private OffsetDateTime watchedAt;

    @Column(name = "created_at", nullable = false)
    private OffsetDateTime createdAt;

    @Column(name = "updated_at", nullable = false)
    private OffsetDateTime updatedAt;

    protected RewatchEpisodeProgressEntity() {
    }

    public RewatchEpisodeProgressEntity(UUID rewatchPassId, int seasonNumber, int episodeNumber) {
        this.rewatchPassId = rewatchPassId;
        this.seasonNumber = seasonNumber;
        this.episodeNumber = episodeNumber;
    }

    @PrePersist
    void onCreate() {
        OffsetDateTime now = OffsetDateTime.now();
        createdAt = now;
        updatedAt = now;
    }

    @PreUpdate
    void onUpdate() {
        updatedAt = OffsetDateTime.now();
    }

    public void markWatched(OffsetDateTime watchedAt) {
        this.watched = true;
        this.watchedAt = watchedAt;
    }

    public void markUnwatched() {
        this.watched = false;
        this.watchedAt = null;
    }

    public UUID getId() { return id; }
    public UUID getRewatchPassId() { return rewatchPassId; }
    public int getSeasonNumber() { return seasonNumber; }
    public int getEpisodeNumber() { return episodeNumber; }
    public boolean isWatched() { return watched; }
    public OffsetDateTime getWatchedAt() { return watchedAt; }
    public OffsetDateTime getCreatedAt() { return createdAt; }
    public OffsetDateTime getUpdatedAt() { return updatedAt; }
}
