package profilemedia

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestCreateUploadValidatesAndBuildsPresignedResponse(t *testing.T) {
	store := &fakeStore{}
	storage := &fakeStorage{uploadURL: "https://upload.example.com"}
	service := NewService(Config{PublicBaseURL: "https://cdn.example.com", AvatarMaxBytes: 100}, store, storage)
	service.newID = func() string { return "123e4567-e89b-12d3-a456-426614174000" }

	response, err := service.CreateUpload(context.Background(), "user-id", CreateUploadRequest{Slot: " avatar ", ContentType: "Image/PNG; charset=utf-8", FileSize: 99})
	if err != nil {
		t.Fatalf("CreateUpload returned error: %v", err)
	}
	if response.ObjectKey != "users/user-id/profile/avatar/123e4567-e89b-12d3-a456-426614174000.png" || response.PublicURL != "https://cdn.example.com/"+response.ObjectKey || response.UploadHeaders["Content-Type"] != "image/png" {
		t.Fatalf("response = %#v, want normalized upload response", response)
	}
	if storage.objectKey != response.ObjectKey || storage.contentType != "image/png" || storage.expiresIn != 600*time.Second {
		t.Fatalf("storage args key=%q contentType=%q expires=%s", storage.objectKey, storage.contentType, storage.expiresIn)
	}
}

func TestCompleteUploadUpdatesUserAndDeletesPreviousManagedObject(t *testing.T) {
	oldURL := "https://cdn.example.com/users/user-id/profile/avatar/123e4567-e89b-12d3-a456-426614174001.png"
	store := &fakeStore{user: User{ID: "user-id", Email: "duck@example.com", Username: "duck", Role: "user", AvatarURL: &oldURL}, found: true}
	storage := &fakeStorage{metadata: ObjectMetadata{ContentType: "image/webp", ContentLength: 42}, metadataFound: true}
	service := NewService(Config{PublicBaseURL: "https://cdn.example.com", AvatarMaxBytes: 100}, store, storage)

	user, err := service.CompleteUpload(context.Background(), "user-id", CompleteUploadRequest{Slot: "avatar", ObjectKey: "users/user-id/profile/avatar/123e4567-e89b-12d3-a456-426614174000.webp"})
	if err != nil {
		t.Fatalf("CompleteUpload returned error: %v", err)
	}
	if user.AvatarURL == nil || *user.AvatarURL != "https://cdn.example.com/users/user-id/profile/avatar/123e4567-e89b-12d3-a456-426614174000.webp" {
		t.Fatalf("user = %#v, want updated avatar", user)
	}
	if storage.deletedKey != "users/user-id/profile/avatar/123e4567-e89b-12d3-a456-426614174001.png" {
		t.Fatalf("deletedKey = %q, want previous managed object deleted", storage.deletedKey)
	}
}

func TestProfileMediaValidationErrors(t *testing.T) {
	service := NewService(Config{}, &fakeStore{}, DisabledStorage{})

	_, err := service.CreateUpload(context.Background(), "user-id", CreateUploadRequest{Slot: "profile", ContentType: "image/png", FileSize: 1})
	assertHTTPError(t, err, http.StatusBadRequest, "Profile media slot must be avatar or banner")

	_, err = service.CreateUpload(context.Background(), "user-id", CreateUploadRequest{Slot: "avatar", ContentType: "image/gif", FileSize: 1})
	assertHTTPError(t, err, http.StatusBadRequest, "Profile media uploads must use image/webp, image/png, or image/jpeg")
}

type fakeStore struct {
	user  User
	found bool
}

func (f *fakeStore) FindUser(context.Context, string) (User, bool, error) {
	return f.user, f.found, nil
}

func (f *fakeStore) UpdateAvatarURL(_ context.Context, _ string, publicURL string) (User, error) {
	f.user.AvatarURL = &publicURL
	return f.user, nil
}

func (f *fakeStore) UpdateBannerURL(_ context.Context, _ string, publicURL string) (User, error) {
	f.user.BannerURL = &publicURL
	return f.user, nil
}

type fakeStorage struct {
	uploadURL     string
	objectKey     string
	contentType   string
	expiresIn     time.Duration
	metadata      ObjectMetadata
	metadataFound bool
	deletedKey    string
}

func (f *fakeStorage) CreatePresignedUploadURL(objectKey string, contentType string, expiresIn time.Duration) (string, error) {
	f.objectKey = objectKey
	f.contentType = contentType
	f.expiresIn = expiresIn
	return f.uploadURL, nil
}

func (f *fakeStorage) ObjectMetadata(string) (ObjectMetadata, bool, error) {
	return f.metadata, f.metadataFound, nil
}

func (f *fakeStorage) DeleteObject(objectKey string) error {
	f.deletedKey = objectKey
	return nil
}

func assertHTTPError(t *testing.T, err error, status int, message string) {
	t.Helper()
	httpErr, ok := err.(interface {
		HTTPStatus() int
		HTTPMessage() string
	})
	if !ok {
		t.Fatalf("error %T does not expose HTTP status", err)
	}
	if httpErr.HTTPStatus() != status || httpErr.HTTPMessage() != message {
		t.Fatalf("error = (%d, %q), want (%d, %q)", httpErr.HTTPStatus(), httpErr.HTTPMessage(), status, message)
	}
}
