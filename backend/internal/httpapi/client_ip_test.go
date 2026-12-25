package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientIPIgnoresForgedForwardedEntries(t *testing.T) {
	tests := []struct {
		name      string
		forwarded []string
		trust     bool
		want      string
		worker    string
	}{
		{"direct to Cloud Run", []string{"203.0.113.7"}, true, "203.0.113.7", ""},
		{"direct to Cloud Run with a forged entry", []string{"10.0.0.1, 203.0.113.7"}, true, "203.0.113.7", ""},
		{"forged entry in its own header line", []string{"10.0.0.1", "203.0.113.7"}, true, "203.0.113.7", ""},
		{"through Cloudflare", []string{"203.0.113.7, 172.70.1.2"}, true, "203.0.113.7", ""},
		{"through Cloudflare with a forged entry", []string{"10.0.0.1, 203.0.113.7,172.70.1.2"}, true, "203.0.113.7", ""},
		{"through Cloudflare over IPv6", []string{"10.0.0.1, 2001:db8::7, 2606:4700::1"}, true, "2001:db8::7", ""},
		{"WARP visitor direct to Cloud Run", []string{"10.0.0.1, 104.28.1.2"}, true, "104.28.1.2", ""},
		{"WARP visitor through Cloudflare", []string{"10.0.0.1, 104.28.1.2, 172.70.1.2"}, true, "104.28.1.2", ""},
		{"invalid last entry", []string{"203.0.113.7, nonsense"}, true, "192.0.2.1", ""},
		{"no header", nil, true, "192.0.2.1", ""},
		{"headers not trusted", []string{"203.0.113.7"}, false, "192.0.2.1", ""},
		{"Worker request through Cloudflare", []string{"203.0.113.7, 172.70.1.2"}, true, "172.70.1.2", "example.com"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := &Server{config: ServerConfig{TrustForwardedHeaders: test.trust}}
			request := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
			request.Header["X-Forwarded-For"] = test.forwarded
			if test.worker != "" {
				request.Header.Set("CF-Worker", test.worker)
			}

			if got := server.clientIP(request); got != test.want {
				t.Fatalf("clientIP() = %q, want %q", got, test.want)
			}
		})
	}
}
