package com.quacktrack.entity;

import com.quacktrack.entity.enums.MediaKind;
import com.quacktrack.entity.enums.RewatchScope;
import com.quacktrack.entity.enums.RewatchStatus;
import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.EnumType;
import jakarta.persistence.Enumerated;
import jakarta.persistence.GeneratedValue;
import jakarta.persistence.Id;
import jakarta.persistence.PrePersist;
import jakarta.persistence.PreUpdate;
import jakarta.persistence.Table;
import java.time.OffsetDateTime;
import java.util.UUID;
import org.hibernate.annotations.JdbcTypeCode;
import org.hibernate.annotations.UuidGenerator;
import org.hibernate.type.SqlTypes;

@Entity
@Table(name = "rewatch_passes", schema = "public")
public class RewatchPassEntity {

    @Id
    @GeneratedValue
    @UuidGenerator
    private UUID id;

    @Column(name = "library_entry_id", nullable = false)
    private UUID libraryEntryId;

    @Enumerated(EnumType.STRING)
    @JdbcTypeCode(SqlTypes.NAMED_ENUM)
    @Column(name = "media_type", nullable = false, columnDefinition = "media_type")
    private MediaKind mediaType;

    @Enumerated(EnumType.STRING)
    @JdbcTypeCode(SqlTypes.NAMED_ENUM)
    @Column(nullable = false, columnDefinition = "rewatch_scope")
    private RewatchScope scope;

    @Column(name = "season_number")
    private Integer seasonNumber;

    @Enumerated(EnumType.STRING)
    @JdbcTypeCode(SqlTypes.NAMED_ENUM)
    @Column(nullable = false, columnDefinition = "rewatch_status")
    private RewatchStatus status;

    @Column(name = "started_at", nullable = false)
    private OffsetDateTime startedAt;

    @Column(name = "completed_at")
    private OffsetDateTime completedAt;

    @Column(name = "created_at", nullable = false)
    private OffsetDateTime createdAt;

    @Column(name = "updated_at", nullable = false)
    private OffsetDateTime updatedAt;

    protected RewatchPassEntity() {
    }

    public static RewatchPassEntity completedMovie(UUID libraryEntryId, OffsetDateTime completedAt) {
        RewatchPassEntity pass = new RewatchPassEntity();
        pass.libraryEntryId = libraryEntryId;
        pass.mediaType = MediaKind.movie;
        pass.scope = RewatchScope.movie;
        pass.status = RewatchStatus.completed;
        pass.startedAt = completedAt;
        pass.completedAt = completedAt;
        return pass;
    }

    public static RewatchPassEntity activeSeason(UUID libraryEntryId, int seasonNumber) {
        RewatchPassEntity pass = new RewatchPassEntity();
        pass.libraryEntryId = libraryEntryId;
        pass.mediaType = MediaKind.tv;
        pass.scope = RewatchScope.season;
        pass.seasonNumber = seasonNumber;
        pass.status = RewatchStatus.active;
        pass.startedAt = OffsetDateTime.now();
        return pass;
    }

    @PrePersist
    void onCreate() {
        OffsetDateTime now = OffsetDateTime.now();
        if (startedAt == null) startedAt = now;
        createdAt = now;
        updatedAt = now;
    }

    @PreUpdate
    void onUpdate() {
        updatedAt = OffsetDateTime.now();
    }

    public void complete(OffsetDateTime completedAt) {
        this.status = RewatchStatus.completed;
        this.completedAt = completedAt;
    }

    public UUID getId() { return id; }
    public UUID getLibraryEntryId() { return libraryEntryId; }
    public MediaKind getMediaType() { return mediaType; }
    public RewatchScope getScope() { return scope; }
    public Integer getSeasonNumber() { return seasonNumber; }
    public RewatchStatus getStatus() { return status; }
    public OffsetDateTime getStartedAt() { return startedAt; }
    public OffsetDateTime getCompletedAt() { return completedAt; }
    public OffsetDateTime getCreatedAt() { return createdAt; }
    public OffsetDateTime getUpdatedAt() { return updatedAt; }
}
