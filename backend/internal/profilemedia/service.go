package profilemedia

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
	"uuid"
)

type Service struct {
	config  Config
	store   Store
	storage StorageClient
	newID   func() string
}

func NewService(config Config, store Store, storage StorageClient) *Service {
	if config.UploadExpirySeconds <= 0 {
		config.UploadExpirySeconds = 600
	}
	if config.AvatarMaxBytes <= 0 {
		config.AvatarMaxBytes = 2 * 1024 * 1024
	}
	if config.BannerMaxBytes <= 0 {
		config.BannerMaxBytes = 5 * 1024 * 1024
	}
	return &Service{config: config, store: store, storage: storage, newID: func() string { return uuid.NewV4().String() }}
}

func (s *Service) CreateUpload(ctx context.Context, userID string, request CreateUploadRequest) (UploadResponse, error) {
	slot, err := normalizeSlot(request.Slot)
	if err != nil {
		return UploadResponse{}, err
	}
	format, err := formatForContentType(request.ContentType)
	if err != nil {
		return UploadResponse{}, err
	}
	if err := s.requireFileSize(slot, request.FileSize); err != nil {
		return UploadResponse{}, err
	}
	if _, err := s.publicBaseURL(); err != nil {
		return UploadResponse{}, err
	}
	objectKey := "users/" + userID + "/profile/" + slot + "/" + s.newID() + "." + format.extension
	uploadURL, err := s.storage.CreatePresignedUploadURL(objectKey, format.contentType, request.FileSize, time.Duration(s.config.UploadExpirySeconds)*time.Second)
	if err != nil {
		return UploadResponse{}, err
	}
	return UploadResponse{
		ObjectKey:     objectKey,
		UploadURL:     uploadURL,
		UploadHeaders: map[string]string{"Content-Type": format.contentType},
	}, nil
}

func (s *Service) CompleteUpload(ctx context.Context, userID string, request CompleteUploadRequest) (User, error) {
	slot, err := normalizeSlot(request.Slot)
	if err != nil {
		return User{}, err
	}
	if !isManagedKeyForUserSlot(userID, slot, request.ObjectKey) {
		return User{}, NewHTTPError(http.StatusBadRequest, "Upload key is not valid for this profile media slot")
	}
	format := formatForObjectKey(request.ObjectKey)
	publicBaseURL, err := s.publicBaseURL()
	if err != nil {
		return User{}, err
	}
	var (
		metadata      ObjectMetadata
		metadataFound bool
		metadataErr   error
		user          User
		userFound     bool
		userErr       error
		wg            sync.WaitGroup
	)
	wg.Go(func() {
		metadata, metadataFound, metadataErr = s.storage.ObjectMetadata(ctx, request.ObjectKey)
	})
	wg.Go(func() {
		user, userFound, userErr = s.store.FindUser(ctx, userID)
	})
	wg.Wait()
	if metadataErr != nil {
		return User{}, metadataErr
	}
	if !metadataFound {
		return User{}, NewHTTPError(http.StatusBadRequest, "Uploaded profile media was not found")
	}
	if normalizeContentType(metadata.ContentType) != format.contentType || metadata.ContentLength <= 0 || metadata.ContentLength > s.maxBytes(slot) {
		s.deleteObject(ctx, request.ObjectKey)
		return User{}, NewHTTPError(http.StatusBadRequest, "Uploaded profile media metadata is invalid")
	}
	if userErr != nil {
		return User{}, userErr
	}
	if !userFound {
		return User{}, NewHTTPError(http.StatusNotFound, "User not found")
	}
	previousURL := user.AvatarURL
	publicURL := publicBaseURL + "/" + request.ObjectKey
	if slot == "avatar" {
		user, err = s.store.UpdateAvatarURL(ctx, userID, publicURL)
	} else {
		previousURL = user.BannerURL
		user, err = s.store.UpdateBannerURL(ctx, userID, publicURL)
	}
	if err != nil {
		return User{}, err
	}
	if previousKey := managedKeyFromPublicURL(publicBaseURL, previousURL); previousKey != "" && previousKey != request.ObjectKey {
		s.deleteObject(ctx, previousKey)
	}
	return user, nil
}

// deleteObject removes an object nothing refers to anymore. It finishes even if
// the client disconnects, since no later request would clean the object up.
func (s *Service) deleteObject(ctx context.Context, objectKey string) {
	if err := s.storage.DeleteObject(context.WithoutCancel(ctx), objectKey); err != nil {
		slog.ErrorContext(ctx, "could not delete profile media object", "object_key", objectKey, "error", err)
	}
}

// DeleteUserMedia removes the stored objects behind a user's avatar and banner.
// URLs outside the managed bucket, such as an imported avatar, are skipped.
func (s *Service) DeleteUserMedia(ctx context.Context, avatarURL *string, bannerURL *string) error {
	publicBaseURL := strings.TrimRight(strings.TrimSpace(s.config.PublicBaseURL), "/")
	if publicBaseURL == "" {
		return nil
	}
	var keys []string
	for _, publicURL := range []*string{avatarURL, bannerURL} {
		if objectKey := managedKeyFromPublicURL(publicBaseURL, publicURL); objectKey != "" {
			keys = append(keys, objectKey)
		}
	}
	failures := make([]error, len(keys))
	var wg sync.WaitGroup
	for i, objectKey := range keys {
		wg.Go(func() { failures[i] = s.storage.DeleteObject(ctx, objectKey) })
	}
	wg.Wait()
	return errors.Join(failures...)
}

type DisabledStorage struct{}

func (DisabledStorage) CreatePresignedUploadURL(string, string, int64, time.Duration) (string, error) {
	return "", NewHTTPError(http.StatusServiceUnavailable, "Profile media uploads are not configured")
}

func (DisabledStorage) ObjectMetadata(context.Context, string) (ObjectMetadata, bool, error) {
	return ObjectMetadata{}, false, NewHTTPError(http.StatusServiceUnavailable, "Profile media uploads are not configured")
}

func (DisabledStorage) DeleteObject(context.Context, string) error {
	return NewHTTPError(http.StatusServiceUnavailable, "Profile media uploads are not configured")
}

type mediaFormat struct {
	contentType string
	extension   string
}

var mediaFormats = []mediaFormat{
	{contentType: "image/webp", extension: "webp"},
	{contentType: "image/png", extension: "png"},
	{contentType: "image/jpeg", extension: "jpg"},
}

func normalizeSlot(raw string) (string, error) {
	slot := strings.ToLower(strings.TrimSpace(raw))
	if slot != "avatar" && slot != "banner" {
		return "", NewHTTPError(http.StatusBadRequest, "Profile media slot must be avatar or banner")
	}
	return slot, nil
}

func formatForContentType(raw string) (mediaFormat, error) {
	normalized := normalizeContentType(raw)
	for _, format := range mediaFormats {
		if format.contentType == normalized {
			return format, nil
		}
	}
	return mediaFormat{}, NewHTTPError(http.StatusBadRequest, "Profile media uploads must use image/webp, image/png, or image/jpeg")
}

func formatForObjectKey(objectKey string) *mediaFormat {
	for _, format := range mediaFormats {
		if strings.HasSuffix(objectKey, "."+format.extension) {
			return &format
		}
	}
	return nil
}

func normalizeContentType(raw string) string {
	mediaType, _, _ := strings.Cut(raw, ";")
	return strings.ToLower(strings.TrimSpace(mediaType))
}

func (s *Service) requireFileSize(slot string, size int64) error {
	if size <= 0 {
		return NewHTTPError(http.StatusBadRequest, slotLabel(slot)+" images must not be empty")
	}
	maxBytes := s.maxBytes(slot)
	if size > maxBytes {
		return NewHTTPError(http.StatusBadRequest, slotLabel(slot)+" images must be "+fmt.Sprint(maxBytes)+" bytes or smaller")
	}
	return nil
}

func (s *Service) maxBytes(slot string) int64 {
	if slot == "avatar" {
		return s.config.AvatarMaxBytes
	}
	return s.config.BannerMaxBytes
}

func slotLabel(slot string) string {
	if slot == "avatar" {
		return "Avatar"
	}
	return "Banner"
}

func (s *Service) publicBaseURL() (string, error) {
	value := strings.TrimRight(strings.TrimSpace(s.config.PublicBaseURL), "/")
	if value == "" {
		return "", NewHTTPError(http.StatusServiceUnavailable, "Profile media public base URL is not configured")
	}
	return value, nil
}

func isManagedKeyForUserSlot(userID string, slot string, objectKey string) bool {
	prefix := "users/" + userID + "/profile/" + slot + "/"
	format := formatForObjectKey(objectKey)
	if format == nil || !strings.HasPrefix(objectKey, prefix) {
		return false
	}
	name := strings.TrimSuffix(strings.TrimPrefix(objectKey, prefix), "."+format.extension)
	return isUUID(name)
}

func managedKeyFromPublicURL(publicBaseURL string, publicURL *string) string {
	if publicURL == nil {
		return ""
	}
	if key, ok := strings.CutPrefix(*publicURL, publicBaseURL+"/"); ok {
		return key
	}
	return ""
}

func isUUID(value string) bool {
	return len(value) == 36 && value[8] == '-' && value[13] == '-' && value[18] == '-' && value[23] == '-'
}
