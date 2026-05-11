package com.quacktrack.entity;

import com.quacktrack.entity.enums.LibraryStatus;
import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.EnumType;
import jakarta.persistence.Enumerated;
import jakarta.persistence.GeneratedValue;
import jakarta.persistence.Id;
import jakarta.persistence.PrePersist;
import jakarta.persistence.PreUpdate;
import jakarta.persistence.Table;
import java.math.BigDecimal;
import java.time.OffsetDateTime;
import java.util.UUID;
import org.hibernate.annotations.JdbcTypeCode;
import org.hibernate.annotations.UuidGenerator;
import org.hibernate.type.SqlTypes;

@Entity
@Table(name = "season_progress", schema = "public")
public class SeasonProgressEntity {

    @Id
    @GeneratedValue
    @UuidGenerator
    private UUID id;

    @Column(name = "library_entry_id", nullable = false)
    private UUID libraryEntryId;

    @Column(name = "season_number", nullable = false)
    private int seasonNumber;

    @Column(name = "watched_episode_count", nullable = false)
    private int watchedEpisodeCount;

    @Column(name = "total_episode_count")
    private Integer totalEpisodeCount;

    @Column(name = "is_completed", nullable = false)
    private boolean completed;

    @Column(name = "last_watched_episode_number")
    private Integer lastWatchedEpisodeNumber;

    @Column(name = "first_watched_at")
    private OffsetDateTime firstWatchedAt;

    @Column(name = "last_watched_at")
    private OffsetDateTime lastWatchedAt;

    @Column(name = "started_at_override")
    private OffsetDateTime startedAtOverride;

    @Column(name = "completed_at_override")
    private OffsetDateTime completedAtOverride;

    @Enumerated(EnumType.STRING)
    @JdbcTypeCode(SqlTypes.NAMED_ENUM)
    @Column(name = "status", columnDefinition = "library_status")
    private LibraryStatus status;

    @Column
    private BigDecimal score;

    @Column(nullable = false)
    private int rewatches;

    @Column(name = "created_at", nullable = false)
    private OffsetDateTime createdAt;

    @Column(name = "updated_at", nullable = false)
    private OffsetDateTime updatedAt;

    protected SeasonProgressEntity() {
    }

    public SeasonProgressEntity(UUID libraryEntryId, int seasonNumber) {
        this.libraryEntryId = libraryEntryId;
        this.seasonNumber = seasonNumber;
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
    public int getWatchedEpisodeCount() { return watchedEpisodeCount; }
    public void setWatchedEpisodeCount(int watchedEpisodeCount) { this.watchedEpisodeCount = watchedEpisodeCount; }
    public Integer getTotalEpisodeCount() { return totalEpisodeCount; }
    public void setTotalEpisodeCount(Integer totalEpisodeCount) { this.totalEpisodeCount = totalEpisodeCount; }
    public boolean isCompleted() { return completed; }
    public void setCompleted(boolean completed) { this.completed = completed; }
    public Integer getLastWatchedEpisodeNumber() { return lastWatchedEpisodeNumber; }
    public void setLastWatchedEpisodeNumber(Integer n) { this.lastWatchedEpisodeNumber = n; }
    public OffsetDateTime getFirstWatchedAt() { return firstWatchedAt; }
    public void setFirstWatchedAt(OffsetDateTime firstWatchedAt) { this.firstWatchedAt = firstWatchedAt; }
    public OffsetDateTime getLastWatchedAt() { return lastWatchedAt; }
    public void setLastWatchedAt(OffsetDateTime lastWatchedAt) { this.lastWatchedAt = lastWatchedAt; }
    public OffsetDateTime getStartedAtOverride() { return startedAtOverride; }
    public void setStartedAtOverride(OffsetDateTime startedAtOverride) { this.startedAtOverride = startedAtOverride; }
    public OffsetDateTime getCompletedAtOverride() { return completedAtOverride; }
    public void setCompletedAtOverride(OffsetDateTime completedAtOverride) { this.completedAtOverride = completedAtOverride; }
    public LibraryStatus getStatus() { return status; }
    public void setStatus(LibraryStatus status) { this.status = status; }
    public BigDecimal getScore() { return score; }
    public void setScore(BigDecimal score) { this.score = score; }
    public int getRewatches() { return rewatches; }
    public void setRewatches(int rewatches) { this.rewatches = rewatches; }
}
