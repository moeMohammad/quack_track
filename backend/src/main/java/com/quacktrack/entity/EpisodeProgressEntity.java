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
@Table(name = "episode_progress", schema = "public")
public class EpisodeProgressEntity {

    @Id
    @GeneratedValue
    @UuidGenerator
    private UUID id;

    @Column(name = "library_entry_id", nullable = false)
    private UUID libraryEntryId;

    @Column(name = "season_number", nullable = false)
    private int seasonNumber;

    @Column(name = "episode_number", nullable = false)
    private int episodeNumber;

    @Column(nullable = false)
    private boolean watched;

    @Column(name = "watch_count", nullable = false)
    private int watchCount;

    @Column(name = "first_watched_at")
    private OffsetDateTime firstWatchedAt;

    @Column(name = "last_watched_at")
    private OffsetDateTime lastWatchedAt;

    @Column(name = "created_at", nullable = false)
    private OffsetDateTime createdAt;

    @Column(name = "updated_at", nullable = false)
    private OffsetDateTime updatedAt;

    protected EpisodeProgressEntity() {
    }

    public EpisodeProgressEntity(UUID libraryEntryId, int seasonNumber, int episodeNumber) {
        this.libraryEntryId = libraryEntryId;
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

    public UUID getId() { return id; }
    public UUID getLibraryEntryId() { return libraryEntryId; }
    public int getSeasonNumber() { return seasonNumber; }
    public int getEpisodeNumber() { return episodeNumber; }
    public boolean isWatched() { return watched; }
    public void setWatched(boolean watched) { this.watched = watched; }
    public int getWatchCount() { return watchCount; }
    public void setWatchCount(int watchCount) { this.watchCount = watchCount; }
    public OffsetDateTime getFirstWatchedAt() { return firstWatchedAt; }
    public void setFirstWatchedAt(OffsetDateTime firstWatchedAt) { this.firstWatchedAt = firstWatchedAt; }
    public OffsetDateTime getLastWatchedAt() { return lastWatchedAt; }
    public void setLastWatchedAt(OffsetDateTime lastWatchedAt) { this.lastWatchedAt = lastWatchedAt; }
}
