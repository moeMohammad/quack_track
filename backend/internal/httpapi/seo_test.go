package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"quacktrack/backend/internal/seo"
)

type stubSEOApp struct{}

func (stubSEOApp) CacheSeconds() int64 { return 3600 }
func (stubSEOApp) RobotsTxt() string {
	return "User-agent: *\nAllow: /\n"
}
func (stubSEOApp) SitemapIndex(context.Context) (string, error) {
	return "<sitemapindex/>", nil
}
func (stubSEOApp) PagesSitemap() (string, error) {
	return "<urlset><url><loc>https://quacktrack.test/</loc></url></urlset>", nil
}
func (stubSEOApp) MediaSitemap(context.Context, string, int) (string, error) {
	return "<urlset/>", nil
}
func (stubSEOApp) UserSitemap(context.Context, int) (string, error) {
	return "<urlset/>", nil
}
func (stubSEOApp) ReviewSitemap(context.Context, int) (string, error) {
	return "<urlset/>", nil
}
func (stubSEOApp) CollectionSitemap(context.Context, int) (string, error) {
	return "<urlset><url><loc>https://quacktrack.test/user/duck/collection/noir</loc></url></urlset>", nil
}
func (stubSEOApp) RenderForPath(context.Context, string) (seo.RenderResponse, error) {
	return seo.RenderResponse{
		Title:         "Browse | QuackTrack",
		Description:   "Browse movies and TV.",
		CanonicalPath: "/browse",
		Robots:        "index,follow",
	}, nil
}

func TestSEOSitemapsETagAndRenderCaching(t *testing.T) {
	server := NewServer(ServerConfig{SEO: stubSEOApp{}})

	// /sitemap.xml serves sitemap index with ETag and supports 304 Not Modified.
	req := httptest.NewRequest(http.MethodGet, "/sitemap.xml", nil)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "<sitemapindex/>" {
		t.Fatalf("GET /sitemap.xml = (%d, %q), want 200 sitemapindex", rec.Code, rec.Body.String())
	}
	etag := rec.Header().Get("ETag")
	if etag == "" {
		t.Fatalf("GET /sitemap.xml missing ETag header")
	}

	condReq := httptest.NewRequest(http.MethodGet, "/sitemap.xml", nil)
	condReq.Header.Set("If-None-Match", etag)
	condRec := httptest.NewRecorder()
	server.ServeHTTP(condRec, condReq)
	if condRec.Code != http.StatusNotModified {
		t.Fatalf("conditional GET /sitemap.xml = %d, want 304", condRec.Code)
	}

	// /sitemap_collections_1.xml proxies to CollectionSitemap.
	colReq := httptest.NewRequest(http.MethodGet, "/sitemap_collections_1.xml", nil)
	colRec := httptest.NewRecorder()
	server.ServeHTTP(colRec, colReq)
	if colRec.Code != http.StatusOK || !strings.Contains(colRec.Body.String(), "/user/duck/collection/noir") {
		t.Fatalf("GET /sitemap_collections_1.xml = (%d, %q), want collection sitemap", colRec.Code, colRec.Body.String())
	}

	// /api/seo/render returns cacheable response with ETag and 304 support.
	renderReq := httptest.NewRequest(http.MethodGet, "/api/seo/render?path=/browse", nil)
	renderRec := httptest.NewRecorder()
	server.ServeHTTP(renderRec, renderReq)
	if renderRec.Code != http.StatusOK {
		t.Fatalf("GET /api/seo/render = %d, want 200", renderRec.Code)
	}
	if cc := renderRec.Header().Get("Cache-Control"); !strings.Contains(cc, "public") || strings.Contains(cc, "no-store") {
		t.Fatalf("Cache-Control = %q, want public cacheable header", cc)
	}
	renderETag := renderRec.Header().Get("ETag")
	if renderETag == "" {
		t.Fatalf("GET /api/seo/render missing ETag")
	}

	condRenderReq := httptest.NewRequest(http.MethodGet, "/api/seo/render?path=/browse", nil)
	condRenderReq.Header.Set("If-None-Match", renderETag)
	condRenderRec := httptest.NewRecorder()
	server.ServeHTTP(condRenderRec, condRenderReq)
	if condRenderRec.Code != http.StatusNotModified {
		t.Fatalf("conditional GET /api/seo/render = %d, want 304", condRenderRec.Code)
	}
}
