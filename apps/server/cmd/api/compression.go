package main

import (
	"path"
	"strings"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
)

// gzipMinLength is the smallest body worth compressing: under about 1 KB the
// response already fits in one packet and the gzip framing eats the saving.
const gzipMinLength = 1024

// compressedFormats are static types that gzip cannot make meaningfully smaller.
var compressedFormats = map[string]bool{
	".avif": true, ".gif": true, ".jpeg": true, ".jpg": true, ".png": true,
	".webp": true, ".woff": true, ".woff2": true,
}

func configureGzip(e *echo.Echo) {
	e.Use(middleware.GzipWithConfig(middleware.GzipConfig{
		MinLength: gzipMinLength,
		Skipper:   skipGzip,
	}))
}

func skipGzip(c echo.Context) bool {
	r := c.Request()
	// A byte range addresses the uncompressed file; compressing the slice would
	// make Content-Range lie about what was sent.
	if r.Header.Get("Range") != "" {
		return true
	}
	// Catalog images are already compressed. A long poll answers in a few bytes,
	// so it would only hold a pooled compressor for the whole wait.
	if strings.HasPrefix(r.URL.Path, "/media/") || c.Path() == "/api/v1/changes" {
		return true
	}
	return compressedFormats[strings.ToLower(path.Ext(r.URL.Path))]
}
