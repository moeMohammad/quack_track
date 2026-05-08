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
@Table(name = "users", schema = "public")
public class UserEntity {

    @Id
    @GeneratedValue
    @UuidGenerator
    private UUID id;

    @Column(nullable = false)
    private String email;

    @Column(nullable = false)
    private String username;

    @Column(nullable = false)
    private String bio;

    @Column(name = "avatar_url")
    private String avatarUrl;

    @Column(name = "banner_url")
    private String bannerUrl;

    @Column(name = "role", insertable = false, updatable = false)
    private String role = "user";

    @Column(name = "account_status", insertable = false, updatable = false)
    private String accountStatus = "active";

    @Column(name = "profile_visibility", insertable = false, updatable = false)
    private String profileVisibility = "public";

    @Column(name = "suspended_until", insertable = false, updatable = false)
    private OffsetDateTime suspendedUntil;

    @Column(name = "moderation_reason", insertable = false, updatable = false)
    private String moderationReason;

    @Column(name = "restriction_started_at", insertable = false, updatable = false)
    private OffsetDateTime restrictionStartedAt;

    @Column(name = "restriction_actioned_by", insertable = false, updatable = false)
    private UUID restrictionActionedBy;

    @Column(name = "ban_delete_after", insertable = false, updatable = false)
    private OffsetDateTime banDeleteAfter;

    @Column(name = "is_active", nullable = false)
    private boolean active = true;

    @Column(name = "age_confirmed_at")
    private OffsetDateTime ageConfirmedAt;

    @Column(name = "terms_accepted_at")
    private OffsetDateTime termsAcceptedAt;

    @Column(name = "email_verified_at")
    private OffsetDateTime emailVerifiedAt;

    @Column(name = "created_at", nullable = false)
    private OffsetDateTime createdAt;

    @Column(name = "updated_at", nullable = false)
    private OffsetDateTime updatedAt;

    protected UserEntity() {
    }

    public UserEntity(String email, String username, String bio, String avatarUrl, String bannerUrl) {
        this.email = email;
        this.username = username;
        this.bio = bio;
        this.avatarUrl = avatarUrl;
        this.bannerUrl = bannerUrl;
        this.active = true;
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

    public UUID getId() {
        return id;
    }

    public String getEmail() {
        return email;
    }

    public String getUsername() {
        return username;
    }

    public String getBio() {
        return bio;
    }

    public void setBio(String bio) {
        this.bio = bio;
    }

    public String getAvatarUrl() {
        return avatarUrl;
    }

    public void setAvatarUrl(String avatarUrl) {
        this.avatarUrl = avatarUrl;
    }

    public String getBannerUrl() {
        return bannerUrl;
    }

    public void setBannerUrl(String bannerUrl) {
        this.bannerUrl = bannerUrl;
    }

    public String getRole() {
        return role == null || role.isBlank() ? "user" : role;
    }

    public String getAccountStatus() {
        return accountStatus == null || accountStatus.isBlank() ? "active" : accountStatus;
    }

    public String getProfileVisibility() {
        return profileVisibility == null || profileVisibility.isBlank() ? "public" : profileVisibility;
    }

    public OffsetDateTime getSuspendedUntil() {
        return suspendedUntil;
    }

    public String getModerationReason() {
        return moderationReason;
    }

    public OffsetDateTime getRestrictionStartedAt() {
        return restrictionStartedAt;
    }

    public UUID getRestrictionActionedBy() {
        return restrictionActionedBy;
    }

    public OffsetDateTime getBanDeleteAfter() {
        return banDeleteAfter;
    }

    public boolean isAccountRestricted() {
        return !"active".equals(getAccountStatus());
    }

    public boolean isSuspensionExpired(OffsetDateTime now) {
        return "suspended".equals(getAccountStatus())
                && suspendedUntil != null
                && !suspendedUntil.isAfter(now);
    }

    public void markRestrictionCleared() {
        accountStatus = "active";
        suspendedUntil = null;
        moderationReason = null;
        restrictionStartedAt = null;
        restrictionActionedBy = null;
        banDeleteAfter = null;
    }

    public OffsetDateTime getAgeConfirmedAt() {
        return ageConfirmedAt;
    }

    public void setAgeConfirmedAt(OffsetDateTime ageConfirmedAt) {
        this.ageConfirmedAt = ageConfirmedAt;
    }

    public OffsetDateTime getTermsAcceptedAt() {
        return termsAcceptedAt;
    }

    public void setTermsAcceptedAt(OffsetDateTime termsAcceptedAt) {
        this.termsAcceptedAt = termsAcceptedAt;
    }

    public OffsetDateTime getEmailVerifiedAt() {
        return emailVerifiedAt;
    }

    public boolean isEmailVerified() {
        return emailVerifiedAt != null;
    }

    public void markEmailVerified(OffsetDateTime emailVerifiedAt) {
        this.emailVerifiedAt = emailVerifiedAt;
    }

    public boolean isActive() {
        return active;
    }

    public OffsetDateTime getCreatedAt() {
        return createdAt;
    }

    public OffsetDateTime getUpdatedAt() {
        return updatedAt;
    }
}
