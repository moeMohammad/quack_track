package com.quacktrack.entity;

import jakarta.persistence.Column;
import jakarta.persistence.Embeddable;
import jakarta.persistence.EmbeddedId;
import jakarta.persistence.Entity;
import jakarta.persistence.PrePersist;
import jakarta.persistence.Table;
import java.io.Serializable;
import java.time.OffsetDateTime;
import java.util.Objects;
import java.util.UUID;

@Entity
@Table(name = "follows", schema = "public")
public class FollowEntity {

    @EmbeddedId
    private FollowId id;

    @Column(name = "created_at", nullable = false)
    private OffsetDateTime createdAt;

    protected FollowEntity() {
    }

    public FollowEntity(UUID followerId, UUID followeeId) {
        this.id = new FollowId(followerId, followeeId);
    }

    @PrePersist
    void onCreate() {
        createdAt = OffsetDateTime.now();
    }

    public FollowId getId() {
        return id;
    }

    public UUID getFollowerId() {
        return id == null ? null : id.followerId;
    }

    public UUID getFolloweeId() {
        return id == null ? null : id.followeeId;
    }

    public OffsetDateTime getCreatedAt() {
        return createdAt;
    }

    @Embeddable
    public static class FollowId implements Serializable {

        @Column(name = "follower_id", nullable = false)
        private UUID followerId;

        @Column(name = "followee_id", nullable = false)
        private UUID followeeId;

        protected FollowId() {
        }

        public FollowId(UUID followerId, UUID followeeId) {
            this.followerId = followerId;
            this.followeeId = followeeId;
        }

        public UUID getFollowerId() {
            return followerId;
        }

        public UUID getFolloweeId() {
            return followeeId;
        }

        @Override
        public boolean equals(Object o) {
            if (this == o) return true;
            if (!(o instanceof FollowId other)) return false;
            return Objects.equals(followerId, other.followerId) && Objects.equals(followeeId, other.followeeId);
        }

        @Override
        public int hashCode() {
            return Objects.hash(followerId, followeeId);
        }
    }
}
