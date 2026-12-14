package guestui

import (
	"errors"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/labstack/echo/v4"
)

// RegisterHandlers mounts the embedded guest SPA static assets and HTML5 fallback onto the Echo router.
func RegisterHandlers(e *echo.Echo) error {
	sub, err := DistFS()
	if err != nil {
		return err
	}

	return RegisterFS(e, sub)
}

// RegisterFS mounts a given fs.FS filesystem onto Echo under /guest. Useful for testing with in-memory filesystems.
func RegisterFS(e *echo.Echo, fsys fs.FS) error {
	fileServer := http.FileServer(http.FS(fsys))

	handler := func(c echo.Context) error {
		reqPath := path.Clean(c.Request().URL.Path)
		if reqPath != "/guest" && !strings.HasPrefix(reqPath, "/guest/") {
			return echo.ErrNotFound
		}

		// Strip /guest prefix before looking up in fsys.
		subPath := strings.TrimPrefix(reqPath, "/guest")
		if subPath == "" {
			subPath = "/"
		}

		cleanRelative := strings.TrimPrefix(subPath, "/")
		if cleanRelative == "" {
			cleanRelative = "index.html"
		}

		// Check if the requested file exists in the embedded filesystem.
		file, err := fsys.Open(cleanRelative)
		if err == nil {
			stat, statErr := file.Stat()
			_ = file.Close()
			if statErr == nil && !stat.IsDir() {
				if cleanRelative == "index.html" {
					c.Response().Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
				} else if strings.HasPrefix(subPath, "/assets/") {
					c.Response().Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}

				req := c.Request().Clone(c.Request().Context())
				urlCopy := *req.URL
				urlCopy.Path = subPath
				urlCopy.RawPath = ""
				req.URL = &urlCopy

				fileServer.ServeHTTP(c.Response(), req)
				return nil
			}
		}

		// If the request targeted an asset or has a file extension, return 404 instead of index.html.
		if strings.HasPrefix(subPath, "/assets/") || (path.Ext(subPath) != "" && path.Ext(subPath) != ".html") {
			return echo.ErrNotFound
		}

		// For all extensionless guest SPA routes (e.g. /guest, /guest/t/:token),
		// serve index.html with Cache-Control: no-cache.
		indexBytes, err := fs.ReadFile(fsys, "index.html")
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return echo.NewHTTPError(http.StatusNotFound, "guest frontend build not found: run 'task guest:build' or 'cd apps/guest && bun run build'")
			}
			return echo.ErrInternalServerError
		}

		c.Response().Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		if c.Request().Method == http.MethodHead {
			c.Response().Header().Set("Content-Type", "text/html; charset=UTF-8")
			return c.NoContent(http.StatusOK)
		}
		return c.HTMLBlob(http.StatusOK, indexBytes)
	}

	e.GET("/guest", handler)
	e.GET("/guest/*", handler)
	e.HEAD("/guest", handler)
	e.HEAD("/guest/*", handler)

	return nil
}
