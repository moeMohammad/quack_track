package profilemedia

import (
	"context"
	"errors"
	"net/http"
	"sync"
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
	mu            sync.Mutex
	deletedKeys   []string
	deleteErr     error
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

func (f *fakeStorage) ObjectMetadata(context.Context, string) (ObjectMetadata, bool, error) {
	return f.metadata, f.metadataFound, nil
}

func (f *fakeStorage) DeleteObject(_ context.Context, objectKey string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deletedKey = objectKey
	f.deletedKeys = append(f.deletedKeys, objectKey)
	return f.deleteErr
}

func TestDeleteUserMediaRemovesManagedObjectsOnly(t *testing.T) {
	storage := &fakeStorage{}
	service := NewService(Config{PublicBaseURL: "https://cdn.example.com/"}, &fakeStore{}, storage)
	avatar := "https://cdn.example.com/users/1/profile/avatar/a.png"
	banner := "https://elsewhere.example.com/banner.png"

	if err := service.DeleteUserMedia(context.Background(), &avatar, &banner); err != nil {
		t.Fatalf("DeleteUserMedia() error = %v", err)
	}

	if len(storage.deletedKeys) != 1 || storage.deletedKeys[0] != "users/1/profile/avatar/a.png" {
		t.Fatalf("deleted keys = %v, want only the managed avatar", storage.deletedKeys)
	}
}

func TestDeleteUserMediaReturnsStorageFailure(t *testing.T) {
	storageErr := errors.New("r2 unavailable")
	service := NewService(Config{PublicBaseURL: "https://cdn.example.com"}, &fakeStore{}, &fakeStorage{deleteErr: storageErr})
	banner := "https://cdn.example.com/users/1/profile/banner/b.png"

	if err := service.DeleteUserMedia(context.Background(), nil, &banner); !errors.Is(err, storageErr) {
		t.Fatalf("DeleteUserMedia() error = %v, want the storage failure", err)
	}
}

func TestDeleteUserMediaWithoutPublicBaseURLDoesNothing(t *testing.T) {
	storage := &fakeStorage{}
	service := NewService(Config{}, &fakeStore{}, storage)
	avatar := "https://cdn.example.com/users/1/profile/avatar/a.png"

	if err := service.DeleteUserMedia(context.Background(), &avatar, nil); err != nil {
		t.Fatalf("DeleteUserMedia() error = %v", err)
	}
	if len(storage.deletedKeys) != 0 {
		t.Fatalf("deleted keys = %v, want none", storage.deletedKeys)
	}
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
