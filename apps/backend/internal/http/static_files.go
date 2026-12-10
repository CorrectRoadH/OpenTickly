package httpapp

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strings"
	"sync"

	"github.com/labstack/echo/v5"
)

var viteAssetHashSuffix = regexp.MustCompile(`-[A-Za-z0-9_-]{8}\.[^/]+$`)

type embeddedWebFiles struct {
	fs.FS
	mu    sync.Mutex
	etags map[string]string
}

func registerStaticWebRoutes(server *echo.Echo, staticFiles fs.FS) {
	handler := newStaticFallbackHandler(staticFiles)
	server.RouteNotFound("/", handler)
	server.RouteNotFound("/*", handler)
}

func newStaticFallbackHandler(staticFiles fs.FS) echo.HandlerFunc {
	files := embeddedWebFiles{FS: staticFiles, etags: make(map[string]string)}
	return func(context *echo.Context) error {
		request := context.Request()
		if request.Method != http.MethodGet && request.Method != http.MethodHead {
			return echo.ErrNotFound
		}
		if isReservedBackendPath(request.URL.Path) {
			return echo.ErrNotFound
		}

		staticPath := strings.TrimPrefix(path.Clean("/"+request.URL.Path), "/")
		if staticPath != "" {
			if _, err := fs.Stat(staticFiles, staticPath); err == nil {
				return files.serve(context, staticPath)
			}
			if path.Ext(staticPath) != "" {
				return echo.ErrNotFound
			}
		}
		return files.serve(context, "index.html")
	}
}

// isReservedBackendPath lists paths the backend owns, so an unmatched method or
// sub-path returns 404 instead of the SPA shell. /oauth/consent is the only
// /oauth/ path rendered by the SPA.
func isReservedBackendPath(requestPath string) bool {
	switch {
	case requestPath == "/web/v1", strings.HasPrefix(requestPath, "/web/v1/"),
		requestPath == "/healthz", requestPath == "/readyz",
		requestPath == "/mcp", strings.HasPrefix(requestPath, "/mcp/"),
		strings.HasPrefix(requestPath, "/.well-known/oauth-"):
		return true
	case requestPath == "/oauth/consent":
		return false
	default:
		return strings.HasPrefix(requestPath, "/oauth/")
	}
}

func (files *embeddedWebFiles) serve(context *echo.Context, filePath string) error {
	file, err := files.Open(filePath)
	if err != nil {
		return echo.ErrNotFound
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if info.IsDir() {
		return files.serve(context, path.Join(filePath, "index.html"))
	}
	content, ok := file.(io.ReadSeeker)
	if !ok {
		return errors.New("embedded file does not implement io.ReadSeeker")
	}

	cacheControl := "no-cache"
	headers := context.Response().Header()
	switch {
	case filePath == "sw.js":
		cacheControl = "no-store"
	case path.Ext(filePath) == ".html":
		policy := headers.Get("Document-Policy")
		if !strings.Contains(policy, "js-profiling") {
			if policy != "" {
				policy += ", "
			}
			headers.Set("Document-Policy", policy+"js-profiling")
		}
	case strings.HasPrefix(filePath, "assets/") && viteAssetHashSuffix.MatchString(path.Base(filePath)):
		cacheControl = "public, max-age=31536000, immutable"
	}
	if cacheControl != "no-store" {
		etag, err := files.etag(filePath, content)
		if err != nil {
			return err
		}
		headers.Set("ETag", etag)
	}
	headers.Set("Cache-Control", cacheControl)
	// Go's MIME table has no .webmanifest entry, so ServeContent would sniff
	// the JSON as text/plain.
	if path.Ext(filePath) == ".webmanifest" {
		headers.Set("Content-Type", "application/manifest+json")
	}
	http.ServeContent(context.Response(), context.Request(), info.Name(), info.ModTime(), content)
	return nil
}

func (files *embeddedWebFiles) etag(filePath string, content io.ReadSeeker) (string, error) {
	files.mu.Lock()
	defer files.mu.Unlock()
	if etag, ok := files.etags[filePath]; ok {
		return etag, nil
	}

	digest := sha256.New()
	if _, err := io.Copy(digest, content); err != nil {
		return "", err
	}
	if _, err := content.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	etag := `"` + hex.EncodeToString(digest.Sum(nil)[:16]) + `"`
	files.etags[filePath] = etag
	return etag, nil
}
