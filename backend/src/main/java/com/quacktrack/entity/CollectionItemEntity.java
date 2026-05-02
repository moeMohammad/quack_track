package com.quacktrack.entity;

import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.GeneratedValue;
import jakarta.persistence.Id;
import jakarta.persistence.PrePersist;
import jakarta.persistence.Table;
import java.time.OffsetDateTime;
import java.util.UUID;
import org.hibernate.annotations.UuidGenerator;

@Entity
@Table(name = "collection_items", schema = "public")
public class CollectionItemEntity {

    @Id
    @GeneratedValue
    @UuidGenerator
    private UUID id;

    @Column(name = "collection_id", nullable = false)
    private UUID collectionId;

    @Column(name = "media_id", nullable = false)
    private UUID mediaId;

    @Column(nullable = false)
    private int position;

    @Column(name = "added_at", nullable = false)
    private OffsetDateTime addedAt;

    protected CollectionItemEntity() {
    }

    public CollectionItemEntity(UUID collectionId, UUID mediaId, int position) {
        this.collectionId = collectionId;
        this.mediaId = mediaId;
        this.position = position;
    }

    @PrePersist
    void onCreate() {
        if (addedAt == null) {
            addedAt = OffsetDateTime.now();
        }
    }

    public void setPosition(int position) {
        this.position = position;
    }

    public UUID getId() { return id; }
    public UUID getCollectionId() { return collectionId; }
    public UUID getMediaId() { return mediaId; }
    public int getPosition() { return position; }
    public OffsetDateTime getAddedAt() { return addedAt; }
}
