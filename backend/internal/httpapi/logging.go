package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
)

const requestIDHeader = "X-Request-ID"

// NewLogger writes JSON using the field names Cloud Logging reads, so entries
// keep their severity and message instead of arriving as plain text.
func NewLogger(out io.Writer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(out, &slog.HandlerOptions{ReplaceAttr: cloudLoggingAttr}))
}

func cloudLoggingAttr(groups []string, attr slog.Attr) slog.Attr {
	if len(groups) > 0 {
		return attr
	}
	switch attr.Key {
	case slog.LevelKey:
		attr.Key = "severity"
		if level, ok := attr.Value.Any().(slog.Level); ok && level == slog.LevelWarn {
			attr.Value = slog.StringValue("WARNING")
		}
	case slog.MessageKey:
		attr.Key = "message"
	}
	return attr
}

// requestWriter carries per-request log context, which lets writeError log
// without every handler having to pass the request along.
type requestWriter struct {
	http.ResponseWriter
	method      string
	path        string
	requestID   string
	wroteHeader bool
}

func newRequestWriter(w http.ResponseWriter, r *http.Request) *requestWriter {
	requestID := newRequestID()
	w.Header().Set(requestIDHeader, requestID)
	// Only the path is kept: query strings can carry password-reset and
	// email-verification tokens.
	return &requestWriter{ResponseWriter: w, method: r.Method, path: loggablePath(r.URL.Path), requestID: requestID}
}

// loggablePath hides calendar feed tokens, which are credentials in the path.
func loggablePath(path string) string {
	if strings.HasPrefix(path, calendarFeedPrefix) {
		return calendarFeedPrefix + "[token]"
	}
	return path
}

func newRequestID() string {
	var id [8]byte
	_, _ = rand.Read(id[:])
	return hex.EncodeToString(id[:])
}

func (w *requestWriter) WriteHeader(status int) {
	w.wroteHeader = true
	w.ResponseWriter.WriteHeader(status)
}

func (w *requestWriter) Write(body []byte) (int, error) {
	w.wroteHeader = true
	return w.ResponseWriter.Write(body)
}

func (w *requestWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *requestWriter) logAttrs() []any {
	return []any{"request_id", w.requestID, "method", w.method, "path", w.path}
}

// recoverPanic must be deferred directly. http.ErrAbortHandler is net/http's
// deliberate way to abort a response, so it is passed through.
func (w *requestWriter) recoverPanic() {
	recovered := recover()
	if recovered == nil {
		return
	}
	if recovered == http.ErrAbortHandler {
		panic(recovered)
	}
	attrs := append(w.logAttrs(), "panic", fmt.Sprint(recovered), "stack_trace", string(debug.Stack()))
	slog.Error("panic serving request", attrs...)
	if !w.wroteHeader {
		writeHTTPError(w, NewHTTPError(http.StatusInternalServerError, "Unexpected server error"))
	}
}

func unwrapRequestWriter(w http.ResponseWriter) (*requestWriter, bool) {
	for w != nil {
		if request, ok := w.(*requestWriter); ok {
			return request, true
		}
		unwrapper, ok := w.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			return nil, false
		}
		w = unwrapper.Unwrap()
	}
	return nil, false
}

func logServerError(w http.ResponseWriter, status int, err error) {
	attrs := []any{"status", status, "error", err}
	if request, ok := unwrapRequestWriter(w); ok {
		attrs = append(attrs, request.logAttrs()...)
	}
	// A client that disconnected mid-request surfaces as a failed query, but
	// nothing is wrong with the server.
	if errors.Is(err, context.Canceled) {
		slog.Info("request canceled", attrs...)
		return
	}
	slog.Error("request failed", attrs...)
}
