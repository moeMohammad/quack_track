package profilemedia

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestR2StorageCreatesPresignedPUTUploadURL(t *testing.T) {
	fixedNow := time.Date(2026, 5, 16, 12, 0, 0, 0, time.UTC)
	storage, err := NewR2Storage(R2Config{
		Endpoint:        "https://account-id.r2.cloudflarestorage.com/",
		Region:          "auto",
		Bucket:          "quack-media",
		AccessKeyID:     "AKIDEXAMPLE",
		SecretAccessKey: "secret",
		Now:             func() time.Time { return fixedNow },
	})
	if err != nil {
		t.Fatalf("NewR2Storage() error = %v", err)
	}

	uploadURL, err := storage.CreatePresignedUploadURL("users/user-id/profile/avatar/123e4567-e89b-12d3-a456-426614174000.png", "image/png", 1234, 10*time.Minute)
	if err != nil {
		t.Fatalf("CreatePresignedUploadURL() error = %v", err)
	}
	parsed, err := url.Parse(uploadURL)
	if err != nil {
		t.Fatalf("parse upload URL: %v", err)
	}

	if parsed.Scheme != "https" || parsed.Host != "account-id.r2.cloudflarestorage.com" {
		t.Fatalf("upload URL host = %s://%s, want R2 endpoint", parsed.Scheme, parsed.Host)
	}
	if parsed.EscapedPath() != "/quack-media/users/user-id/profile/avatar/123e4567-e89b-12d3-a456-426614174000.png" {
		t.Fatalf("upload URL path = %q, want path-style bucket/object", parsed.EscapedPath())
	}
	query := parsed.Query()
	assertQueryValue(t, query, "X-Amz-Algorithm", "AWS4-HMAC-SHA256")
	assertQueryValue(t, query, "X-Amz-Content-Sha256", "UNSIGNED-PAYLOAD")
	assertQueryValue(t, query, "X-Amz-Credential", "AKIDEXAMPLE/20260516/auto/s3/aws4_request")
	assertQueryValue(t, query, "X-Amz-Date", "20260516T120000Z")
	assertQueryValue(t, query, "X-Amz-Expires", "600")
	assertQueryValue(t, query, "X-Amz-SignedHeaders", "content-length;content-type;host")
	assertQueryValue(t, query, "X-Amz-Signature", "054d146625ffa40758c2d741338e2d68b85ce6bce265c9dd33aad332c1caf170")
}

func TestR2StorageReadsMetadataAndDeletesObject(t *testing.T) {
	fixedNow := time.Date(2026, 5, 16, 12, 0, 0, 0, time.UTC)
	var requests []*http.Request
	client := &http.Client{Transport: r2RoundTripFunc(func(request *http.Request) (*http.Response, error) {
		requests = append(requests, request)
		switch request.Method {
		case http.MethodHead:
			return &http.Response{
				StatusCode:    http.StatusOK,
				ContentLength: 420,
				Header:        http.Header{"Content-Type": []string{"image/webp"}},
				Body:          io.NopCloser(strings.NewReader("")),
				Request:       request,
				Proto:         "HTTP/1.1",
				ProtoMajor:    1,
				ProtoMinor:    1,
			}, nil
		case http.MethodDelete:
			return &http.Response{
				StatusCode: http.StatusNoContent,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader("")),
				Request:    request,
			}, nil
		default:
			t.Fatalf("unexpected method %s", request.Method)
			return nil, nil
		}
	})}
	storage, err := NewR2Storage(R2Config{
		Endpoint:        "https://account-id.r2.cloudflarestorage.com",
		Region:          "auto",
		Bucket:          "quack-media",
		AccessKeyID:     "AKIDEXAMPLE",
		SecretAccessKey: "secret",
		HTTPClient:      client,
		Now:             func() time.Time { return fixedNow },
	})
	if err != nil {
		t.Fatalf("NewR2Storage() error = %v", err)
	}

	metadata, found, err := storage.ObjectMetadata(context.Background(), "users/user-id/profile/avatar/123e4567-e89b-12d3-a456-426614174000.webp")
	if err != nil {
		t.Fatalf("ObjectMetadata() error = %v", err)
	}
	if !found || metadata.ContentType != "image/webp" || metadata.ContentLength != 420 {
		t.Fatalf("metadata=%#v found=%v, want image/webp metadata", metadata, found)
	}
	if err := storage.DeleteObject(context.Background(), "users/user-id/profile/avatar/123e4567-e89b-12d3-a456-426614174000.webp"); err != nil {
		t.Fatalf("DeleteObject() error = %v", err)
	}
	if len(requests) != 2 {
		t.Fatalf("requests = %d, want HEAD and DELETE", len(requests))
	}
	signatures := map[string]string{
		http.MethodHead:   "7df3dc15b2e4c4c18640c15114e1069a3b4c7a90a80199d24d936e9a1b9a7d2a",
		http.MethodDelete: "285cef2362f7c9d854bd6e105a43cffbfd2235503dae26955890ca5ce725a3aa",
	}
	for _, request := range requests {
		if request.URL.Path != "/quack-media/users/user-id/profile/avatar/123e4567-e89b-12d3-a456-426614174000.webp" {
			t.Fatalf("%s path = %q, want path-style bucket/object", request.Method, request.URL.Path)
		}
		wantAuthorization := "AWS4-HMAC-SHA256 Credential=AKIDEXAMPLE/20260516/auto/s3/aws4_request, SignedHeaders=host;x-amz-content-sha256;x-amz-date, Signature=" + signatures[request.Method]
		if got := request.Header.Get("Authorization"); got != wantAuthorization {
			t.Fatalf("%s Authorization = %q, want %q", request.Method, got, wantAuthorization)
		}
		if request.Header.Get("X-Amz-Date") != "20260516T120000Z" || request.Header.Get("X-Amz-Content-Sha256") != "UNSIGNED-PAYLOAD" {
			t.Fatalf("%s headers = %#v, want SigV4 date and payload hash", request.Method, request.Header)
		}
	}
}

func TestR2ConfiguredRequiresCompleteSettings(t *testing.T) {
	if R2Configured(R2Config{Endpoint: "https://account.r2.cloudflarestorage.com", Bucket: "bucket", AccessKeyID: "key"}) {
		t.Fatal("R2Configured() = true with missing secret, want false")
	}
	if !R2Configured(R2Config{Endpoint: "https://account.r2.cloudflarestorage.com", Bucket: "bucket", AccessKeyID: "key", SecretAccessKey: "secret"}) {
		t.Fatal("R2Configured() = false with complete settings, want true")
	}
}

func assertQueryValue(t *testing.T, query url.Values, key string, want string) {
	t.Helper()
	if got := query.Get(key); got != want {
		t.Fatalf("query[%s] = %q, want %q", key, got, want)
	}
}

type r2RoundTripFunc func(*http.Request) (*http.Response, error)

func (f r2RoundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}
