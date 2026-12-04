package profilemedia

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const unsignedPayload = "UNSIGNED-PAYLOAD"

type R2Config struct {
	Endpoint        string
	Region          string
	Bucket          string
	AccessKeyID     string
	SecretAccessKey string
	HTTPClient      *http.Client
	Now             func() time.Time
}

type R2Storage struct {
	endpoint        url.URL
	region          string
	bucket          string
	accessKeyID     string
	secretAccessKey string
	client          *http.Client
	now             func() time.Time
}

func R2Configured(config R2Config) bool {
	return strings.TrimSpace(config.Endpoint) != "" &&
		strings.TrimSpace(config.Bucket) != "" &&
		strings.TrimSpace(config.AccessKeyID) != "" &&
		strings.TrimSpace(config.SecretAccessKey) != ""
}

func NewR2Storage(config R2Config) (*R2Storage, error) {
	endpoint, err := url.Parse(strings.TrimSpace(config.Endpoint))
	if err != nil {
		return nil, fmt.Errorf("invalid PROFILE_MEDIA_R2_ENDPOINT: %w", err)
	}
	if endpoint.Scheme == "" || endpoint.Host == "" {
		return nil, fmt.Errorf("invalid PROFILE_MEDIA_R2_ENDPOINT")
	}
	region := strings.TrimSpace(config.Region)
	if region == "" {
		region = "auto"
	}
	client := config.HTTPClient
	if client == nil {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.MaxIdleConnsPerHost = 16
		client = &http.Client{
			Timeout:   10 * time.Second,
			Transport: transport,
		}
	}
	now := config.Now
	if now == nil {
		now = time.Now
	}
	endpoint.RawQuery = ""
	endpoint.Fragment = ""
	return &R2Storage{
		endpoint:        *endpoint,
		region:          region,
		bucket:          strings.Trim(strings.TrimSpace(config.Bucket), "/"),
		accessKeyID:     strings.TrimSpace(config.AccessKeyID),
		secretAccessKey: strings.TrimSpace(config.SecretAccessKey),
		client:          client,
		now:             now,
	}, nil
}

func (s *R2Storage) CreatePresignedUploadURL(objectKey string, contentType string, expiresIn time.Duration) (string, error) {
	if expiresIn <= 0 {
		return "", fmt.Errorf("profile media upload expiry must be positive")
	}
	expiresSeconds := int64(expiresIn / time.Second)
	now := s.now().UTC()
	dateStamp := now.Format("20060102")
	amzDate := now.Format("20060102T150405Z")
	scope := s.credentialScope(dateStamp)
	objectURL := s.objectURL(objectKey)

	query := objectURL.Query()
	query.Set("X-Amz-Algorithm", "AWS4-HMAC-SHA256")
	query.Set("X-Amz-Content-Sha256", unsignedPayload)
	query.Set("X-Amz-Credential", s.accessKeyID+"/"+scope)
	query.Set("X-Amz-Date", amzDate)
	query.Set("X-Amz-Expires", strconv.FormatInt(expiresSeconds, 10))
	query.Set("X-Amz-SignedHeaders", "content-type;host")

	canonicalRequest := strings.Join([]string{
		http.MethodPut,
		awsPathEncode(objectURL.EscapedPath()),
		canonicalQuery(query),
		"content-type:" + strings.TrimSpace(contentType) + "\n" +
			"host:" + objectURL.Host + "\n",
		"content-type;host",
		unsignedPayload,
	}, "\n")
	signature := s.signature(dateStamp, amzDate, scope, canonicalRequest)
	query.Set("X-Amz-Signature", signature)
	objectURL.RawQuery = canonicalQuery(query)
	return objectURL.String(), nil
}

func (s *R2Storage) ObjectMetadata(ctx context.Context, objectKey string) (ObjectMetadata, bool, error) {
	request, err := s.signedRequest(ctx, http.MethodHead, objectKey)
	if err != nil {
		return ObjectMetadata{}, false, err
	}
	response, err := s.client.Do(request)
	if err != nil {
		return ObjectMetadata{}, false, err
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, response.Body)
	if response.StatusCode == http.StatusNotFound {
		return ObjectMetadata{}, false, nil
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return ObjectMetadata{}, false, fmt.Errorf("could not read profile media metadata: r2 returned %d", response.StatusCode)
	}
	contentLength := response.ContentLength
	if contentLength < 0 {
		contentLength, _ = strconv.ParseInt(response.Header.Get("Content-Length"), 10, 64)
	}
	return ObjectMetadata{
		ContentType:   response.Header.Get("Content-Type"),
		ContentLength: contentLength,
	}, true, nil
}

func (s *R2Storage) DeleteObject(ctx context.Context, objectKey string) error {
	request, err := s.signedRequest(ctx, http.MethodDelete, objectKey)
	if err != nil {
		return err
	}
	response, err := s.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, response.Body)
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("could not delete profile media object: r2 returned %d", response.StatusCode)
	}
	return nil
}

func (s *R2Storage) signedRequest(ctx context.Context, method string, objectKey string) (*http.Request, error) {
	now := s.now().UTC()
	dateStamp := now.Format("20060102")
	amzDate := now.Format("20060102T150405Z")
	scope := s.credentialScope(dateStamp)
	objectURL := s.objectURL(objectKey)
	request, err := http.NewRequestWithContext(ctx, method, objectURL.String(), nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("X-Amz-Content-Sha256", unsignedPayload)
	request.Header.Set("X-Amz-Date", amzDate)

	signedHeaders := "host;x-amz-content-sha256;x-amz-date"
	canonicalHeaders := "host:" + objectURL.Host + "\n" +
		"x-amz-content-sha256:" + unsignedPayload + "\n" +
		"x-amz-date:" + amzDate + "\n"
	canonicalRequest := strings.Join([]string{
		method,
		awsPathEncode(objectURL.EscapedPath()),
		"",
		canonicalHeaders,
		signedHeaders,
		unsignedPayload,
	}, "\n")
	signature := s.signature(dateStamp, amzDate, scope, canonicalRequest)
	request.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+s.accessKeyID+"/"+scope+", SignedHeaders="+signedHeaders+", Signature="+signature)
	return request, nil
}

func (s *R2Storage) objectURL(objectKey string) url.URL {
	objectURL := s.endpoint
	prefix := strings.TrimRight(objectURL.Path, "/")
	cleanKey := strings.TrimLeft(objectKey, "/")
	objectURL.Path = prefix + "/" + s.bucket + "/" + cleanKey
	objectURL.RawPath = ""
	objectURL.RawQuery = ""
	return objectURL
}

func (s *R2Storage) credentialScope(dateStamp string) string {
	return dateStamp + "/" + s.region + "/s3/aws4_request"
}

func (s *R2Storage) signature(dateStamp string, amzDate string, scope string, canonicalRequest string) string {
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")
	signingKey := hmacSHA256([]byte("AWS4"+s.secretAccessKey), dateStamp)
	signingKey = hmacSHA256(signingKey, s.region)
	signingKey = hmacSHA256(signingKey, "s3")
	signingKey = hmacSHA256(signingKey, "aws4_request")
	return hex.EncodeToString(hmacSHA256(signingKey, stringToSign))
}

func canonicalQuery(values url.Values) string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(values))
	for _, key := range keys {
		items := append([]string(nil), values[key]...)
		sort.Strings(items)
		for _, value := range items {
			parts = append(parts, awsQueryEncode(key)+"="+awsQueryEncode(value))
		}
	}
	return strings.Join(parts, "&")
}

func awsPathEncode(path string) string {
	segments := strings.Split(path, "/")
	for index, segment := range segments {
		segments[index] = awsQueryEncode(segment)
	}
	return strings.Join(segments, "/")
}

func awsQueryEncode(value string) string {
	var builder strings.Builder
	for _, b := range []byte(value) {
		if (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '-' || b == '_' || b == '.' || b == '~' {
			builder.WriteByte(b)
			continue
		}
		builder.WriteByte('%')
		builder.WriteString(strings.ToUpper(hex.EncodeToString([]byte{b})))
	}
	return builder.String()
}

func sha256Hex(value []byte) string {
	sum := sha256.Sum256(value)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, value string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(value))
	return mac.Sum(nil)
}
