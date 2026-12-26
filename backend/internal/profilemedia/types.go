package profilemedia

import (
	"context"
	"time"
)

type Config struct {
	PublicBaseURL       string
	UploadExpirySeconds int64
	AvatarMaxBytes      int64
	BannerMaxBytes      int64
}

type Store interface {
	FindUser(context.Context, string) (User, bool, error)
	UpdateAvatarURL(context.Context, string, string) (User, error)
	UpdateBannerURL(context.Context, string, string) (User, error)
}

type StorageClient interface {
	CreatePresignedUploadURL(objectKey string, contentType string, contentLength int64, expiresIn time.Duration) (string, error)
	ObjectMetadata(ctx context.Context, objectKey string) (ObjectMetadata, bool, error)
	DeleteObject(ctx context.Context, objectKey string) error
}

type ObjectMetadata struct {
	ContentType   string
	ContentLength int64
}

type User struct {
	ID            string  `json:"id"`
	Email         string  `json:"email"`
	Username      string  `json:"username"`
	Role          string  `json:"role"`
	IsCritic      bool    `json:"isCritic"`
	Bio           string  `json:"bio"`
	AvatarURL     *string `json:"avatarUrl"`
	BannerURL     *string `json:"bannerUrl"`
	EmailVerified bool    `json:"emailVerified"`
}

type CreateUploadRequest struct {
	Slot        string `json:"slot"`
	ContentType string `json:"contentType"`
	FileSize    int64  `json:"fileSize"`
}

type CompleteUploadRequest struct {
	Slot      string `json:"slot"`
	ObjectKey string `json:"objectKey"`
}

type UploadResponse struct {
	ObjectKey     string            `json:"objectKey"`
	UploadURL     string            `json:"uploadUrl"`
	UploadHeaders map[string]string `json:"uploadHeaders"`
}
