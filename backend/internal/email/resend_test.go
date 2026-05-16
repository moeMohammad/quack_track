package email

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestResendSenderSendsPasswordResetEmail(t *testing.T) {
	var got struct {
		method        string
		path          string
		authorization string
		contentType   string
		userAgent     string
		body          map[string]any
	}
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		got.method = r.Method
		got.path = r.URL.Path
		got.authorization = r.Header.Get("Authorization")
		got.contentType = r.Header.Get("Content-Type")
		got.userAgent = r.Header.Get("User-Agent")
		if err := json.NewDecoder(r.Body).Decode(&got.body); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"id":"email-id"}`)),
			Header:     make(http.Header),
		}, nil
	})}

	sender := NewResendSender(Config{
		APIKey:     "re_test",
		FromEmail:  "QuackTrack <noreply@quacktrack.test>",
		BaseURL:    "https://resend.test",
		HTTPClient: client,
	})

	if err := sender.SendPasswordResetEmail(t.Context(), "duck@example.com", "https://app.test/reset-password?token=abc"); err != nil {
		t.Fatalf("SendPasswordResetEmail() error = %v", err)
	}
	if got.method != http.MethodPost || got.path != "/emails" {
		t.Fatalf("request = %s %s, want POST /emails", got.method, got.path)
	}
	if got.authorization != "Bearer re_test" || got.contentType != "application/json" || got.userAgent == "" {
		t.Fatalf("headers auth=%q content-type=%q user-agent=%q", got.authorization, got.contentType, got.userAgent)
	}
	assertPayloadValue(t, got.body, "from", "QuackTrack <noreply@quacktrack.test>")
	assertPayloadValue(t, got.body, "to", "duck@example.com")
	assertPayloadValue(t, got.body, "subject", "Reset your QuackTrack password")
	if got.body["html"] == "" || got.body["text"] == "" {
		t.Fatalf("body = %#v, want html and text bodies", got.body)
	}
}

func TestResendSenderRequiresConfigurationAndSurfacesAPIError(t *testing.T) {
	sender := NewResendSender(Config{})
	err := sender.SendVerificationEmail(t.Context(), "duck@example.com", "https://api.test/api/auth/verify-email?token=abc")
	if err == nil || err.Error() != "Resend email verification is not configured" {
		t.Fatalf("SendVerificationEmail() error = %v, want configuration error", err)
	}

	client := &http.Client{Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusUnprocessableEntity,
			Body:       io.NopCloser(strings.NewReader(`{"message":"invalid from"}`)),
			Header:     make(http.Header),
		}, nil
	})}
	sender = NewResendSender(Config{
		APIKey:     "re_test",
		FromEmail:  "QuackTrack <bad>",
		BaseURL:    "https://resend.test",
		HTTPClient: client,
	})
	err = sender.SendVerificationEmail(t.Context(), "duck@example.com", "https://api.test/api/auth/verify-email?token=abc")
	if err == nil || err.Error() != "could not send verification email: resend returned 422" {
		t.Fatalf("SendVerificationEmail() error = %v, want API status error", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func assertPayloadValue(t *testing.T, body map[string]any, key string, want string) {
	t.Helper()
	if got, ok := body[key].(string); !ok || got != want {
		t.Fatalf("payload[%s] = %#v, want %q", key, body[key], want)
	}
}
