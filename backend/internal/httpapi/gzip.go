package httpapi

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"strings"
	"sync"
)

const gzipMinBytes = 1024

var gzipWriterPool = sync.Pool{
	New: func() any {
		writer, _ := gzip.NewWriterLevel(io.Discard, gzip.DefaultCompression)
		return writer
	},
}

func acceptsGzip(r *http.Request) bool {
	if r.Method == http.MethodHead || r.Method == http.MethodOptions {
		return false
	}
	header := r.Header.Get("Accept-Encoding")
	if header == "" {
		return false
	}
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		name, params, _ := strings.Cut(part, ";")
		if !strings.EqualFold(strings.TrimSpace(name), "gzip") {
			continue
		}
		if strings.Contains(strings.ToLower(params), "q=0") && !strings.Contains(strings.ToLower(params), "q=0.") {
			return false
		}
		return true
	}
	return false
}

func isCompressibleContentType(contentType string) bool {
	mediaType, _, _ := strings.Cut(contentType, ";")
	mediaType = strings.TrimSpace(strings.ToLower(mediaType))
	switch mediaType {
	case "application/json",
		"application/xml",
		"text/xml",
		"text/plain",
		"text/html",
		"text/calendar",
		"application/javascript",
		"text/css",
		"image/svg+xml":
		return true
	}
	return strings.HasSuffix(mediaType, "+json") || strings.HasSuffix(mediaType, "+xml")
}

// gzipResponseWriter buffers up to gzipMinBytes so small responses skip
// compression overhead, while larger compressible payloads stream through a
// pooled gzip.Writer. It implements Unwrap so requestWriter error logging works.
type gzipResponseWriter struct {
	http.ResponseWriter
	buf         bytes.Buffer
	gz          *gzip.Writer
	status      int
	wroteHeader bool
	decided     bool
	compress    bool
}

func (w *gzipResponseWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	w.wroteHeader = true
	w.status = status
	if status < 200 || status == http.StatusNoContent || status == http.StatusNotModified || w.Header().Get("Content-Encoding") != "" {
		w.decided = true
		w.compress = false
		w.ResponseWriter.WriteHeader(status)
	}
}

func (w *gzipResponseWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	if w.decided {
		if w.compress {
			return w.gz.Write(p)
		}
		return w.ResponseWriter.Write(p)
	}

	if w.buf.Len()+len(p) < gzipMinBytes {
		return w.buf.Write(p)
	}

	contentType := w.Header().Get("Content-Type")
	if contentType == "" {
		sample := append(append([]byte(nil), w.buf.Bytes()...), p...)
		contentType = http.DetectContentType(sample)
	}
	if isCompressibleContentType(contentType) && w.Header().Get("Content-Encoding") == "" {
		w.startGzip()
		if w.buf.Len() > 0 {
			if _, err := w.gz.Write(w.buf.Bytes()); err != nil {
				return 0, err
			}
			w.buf.Reset()
		}
		return w.gz.Write(p)
	}

	w.startPlain()
	if w.buf.Len() > 0 {
		if _, err := w.ResponseWriter.Write(w.buf.Bytes()); err != nil {
			return 0, err
		}
		w.buf.Reset()
	}
	return w.ResponseWriter.Write(p)
}

func (w *gzipResponseWriter) startGzip() {
	w.decided = true
	w.compress = true
	header := w.Header()
	header.Set("Content-Encoding", "gzip")
	header.Del("Content-Length")
	addVaryHeader(w.ResponseWriter, "Accept-Encoding")
	if etag := header.Get("ETag"); etag != "" && !strings.HasPrefix(etag, "W/") {
		header.Set("ETag", "W/"+etag)
	}
	w.ResponseWriter.WriteHeader(w.status)
	gz := gzipWriterPool.Get().(*gzip.Writer)
	gz.Reset(w.ResponseWriter)
	w.gz = gz
}

func (w *gzipResponseWriter) startPlain() {
	w.decided = true
	w.compress = false
	w.ResponseWriter.WriteHeader(w.status)
}

func (w *gzipResponseWriter) Close() {
	if w.gz != nil {
		_ = w.gz.Close()
		w.gz.Reset(io.Discard)
		gzipWriterPool.Put(w.gz)
		w.gz = nil
		return
	}
	if w.wroteHeader && !w.decided {
		w.startPlain()
		if w.buf.Len() > 0 {
			_, _ = w.ResponseWriter.Write(w.buf.Bytes())
			w.buf.Reset()
		}
	}
}

func (w *gzipResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
