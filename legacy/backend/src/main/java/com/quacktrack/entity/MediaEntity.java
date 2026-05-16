package com.quacktrack.entity;

import com.quacktrack.entity.enums.MediaKind;
import com.quacktrack.entity.enums.MediaVariant;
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
import java.time.LocalDate;
import java.time.OffsetDateTime;
import java.util.UUID;
import org.hibernate.annotations.ColumnTransformer;
import org.hibernate.annotations.JdbcTypeCode;
import org.hibernate.annotations.UuidGenerator;
import org.hibernate.type.SqlTypes;

@Entity
@Table(name = "media", schema = "public")
public class MediaEntity {

    @Id
    @GeneratedValue
    @UuidGenerator
    private UUID id;

    @Enumerated(EnumType.STRING)
    @JdbcTypeCode(SqlTypes.NAMED_ENUM)
    @Column(name = "media_type", nullable = false, columnDefinition = "media_type")
    private MediaKind mediaType;

    @Column(name = "tmdb_id", nullable = false)
    private long tmdbId;

    @Enumerated(EnumType.STRING)
    @JdbcTypeCode(SqlTypes.NAMED_ENUM)
    @Column(name = "media_variant", nullable = false, columnDefinition = "media_variant")
    private MediaVariant mediaVariant = MediaVariant.main;

    @Column(name = "parent_media_id")
    private UUID parentMediaId;

    @Column(name = "variant_season_number")
    private Integer variantSeasonNumber;

    @Column(nullable = false)
    private String title;

    @Column(name = "original_title")
    private String originalTitle;

    @Column
    private String overview;

    @Column(name = "release_year")
    private Integer releaseYear;

    @Column(name = "release_date")
    private LocalDate releaseDate;

    @Column(name = "poster_path")
    private String posterPath;

    @Column(name = "backdrop_path")
    private String backdropPath;

    @Column(name = "rating_10")
    private BigDecimal rating10;

    @Column(name = "vote_count")
    private Integer voteCount;

    @Column(name = "genres", columnDefinition = "text[]")
    @org.hibernate.annotations.JdbcTypeCode(org.hibernate.type.SqlTypes.ARRAY)
    private String[] genres;

    @Column(name = "runtime_minutes")
    private Integer runtimeMinutes;

    @Column(name = "metadata", columnDefinition = "jsonb")
    @ColumnTransformer(write = "?::jsonb")
    private String metadata;

    @Column(name = "created_at", nullable = false)
    private OffsetDateTime createdAt;

    @Column(name = "updated_at", nullable = false)
    private OffsetDateTime updatedAt;

    protected MediaEntity() {
    }

    public MediaEntity(MediaKind mediaType, long tmdbId, String title) {
        this.mediaType = mediaType;
        this.tmdbId = tmdbId;
        this.title = title;
        this.mediaVariant = MediaVariant.main;
    }

    public MediaEntity(MediaKind mediaType, long tmdbId, String title, MediaVariant mediaVariant) {
        this.mediaType = mediaType;
        this.tmdbId = tmdbId;
        this.title = title;
        this.mediaVariant = mediaVariant == null ? MediaVariant.main : mediaVariant;
    }

    @PrePersist
    void onCreate() {
        OffsetDateTime now = OffsetDateTime.now();
        createdAt = now;
        updatedAt = now;
        if (metadata == null) metadata = "{}";
    }

    @PreUpdate
    void onUpdate() {
        updatedAt = OffsetDateTime.now();
    }

    public UUID getId() { return id; }
    public MediaKind getMediaType() { return mediaType; }
    public long getTmdbId() { return tmdbId; }
    public MediaVariant getMediaVariant() { return mediaVariant; }
    public void setMediaVariant(MediaVariant mediaVariant) { this.mediaVariant = mediaVariant == null ? MediaVariant.main : mediaVariant; }
    public UUID getParentMediaId() { return parentMediaId; }
    public void setParentMediaId(UUID parentMediaId) { this.parentMediaId = parentMediaId; }
    public Integer getVariantSeasonNumber() { return variantSeasonNumber; }
    public void setVariantSeasonNumber(Integer variantSeasonNumber) { this.variantSeasonNumber = variantSeasonNumber; }
    public String getTitle() { return title; }
    public void setTitle(String title) { this.title = title; }
    public String getOriginalTitle() { return originalTitle; }
    public void setOriginalTitle(String originalTitle) { this.originalTitle = originalTitle; }
    public String getOverview() { return overview; }
    public void setOverview(String overview) { this.overview = overview; }
    public Integer getReleaseYear() { return releaseYear; }
    public void setReleaseYear(Integer releaseYear) { this.releaseYear = releaseYear; }
    public LocalDate getReleaseDate() { return releaseDate; }
    public void setReleaseDate(LocalDate releaseDate) { this.releaseDate = releaseDate; }
    public String getPosterPath() { return posterPath; }
    public void setPosterPath(String posterPath) { this.posterPath = posterPath; }
    public String getBackdropPath() { return backdropPath; }
    public void setBackdropPath(String backdropPath) { this.backdropPath = backdropPath; }
    public BigDecimal getRating10() { return rating10; }
    public void setRating10(BigDecimal rating10) { this.rating10 = rating10; }
    public Integer getVoteCount() { return voteCount; }
    public void setVoteCount(Integer voteCount) { this.voteCount = voteCount; }
    public String[] getGenres() { return genres; }
    public void setGenres(String[] genres) { this.genres = genres; }
    public Integer getRuntimeMinutes() { return runtimeMinutes; }
    public void setRuntimeMinutes(Integer runtimeMinutes) { this.runtimeMinutes = runtimeMinutes; }
    public String getMetadata() { return metadata; }
    public void setMetadata(String metadata) { this.metadata = metadata == null || metadata.isBlank() ? "{}" : metadata; }
    public OffsetDateTime getCreatedAt() { return createdAt; }
    public OffsetDateTime getUpdatedAt() { return updatedAt; }
}
