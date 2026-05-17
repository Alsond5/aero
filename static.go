package aero

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// StaticConfig configures the behaviour of [App.Static].
// All fields are optional.
type StaticConfig struct {
	// Index is the file served when a directory is requested.
	// Defaults to "index.html".
	Index string

	// Browse enables directory listing when no index file is found.
	// Disabled by default.
	Browse bool

	// MaxAge sets the Cache-Control max-age directive in seconds.
	// Zero disables the header entirely.
	MaxAge int

	// NotFoundHandler is called when the requested file does not exist.
	// Defaults to the app's NotFoundHandler.
	NotFoundHandler NotFoundHandler
}

func defaultStaticConfig() StaticConfig {
	return StaticConfig{
		Index: "index.html",
	}
}

func serveStatic(c *Ctx, reqPath, prefix, absRoot, cacheControl string, cfg StaticConfig, notFound NotFoundHandler) error {
	rel := strings.TrimPrefix(reqPath, prefix)
	if rel == "" || rel == "/" {
		rel = "/" + cfg.Index
	}

	fullPath := filepath.Join(absRoot, filepath.FromSlash(rel))

	rootWithSep := absRoot + string(filepath.Separator)
	if fullPath != absRoot && !strings.HasPrefix(fullPath, rootWithSep) {
		notFound(c)
		return nil
	}

	stat, err := os.Stat(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			notFound(c)
			return nil
		}
		return err
	}

	if stat.IsDir() {
		indexPath := filepath.Join(fullPath, cfg.Index)
		if istat, err := os.Stat(indexPath); err == nil && !istat.IsDir() {
			return sendStaticFile(c, indexPath, cacheControl)
		}

		if cfg.Browse {
			return browseDir(c, reqPath, fullPath)
		}

		notFound(c)
		return nil
	}

	return sendStaticFile(c, fullPath, cacheControl)
}

func sendStaticFile(c *Ctx, fullPath, cacheControl string) error {
	f, err := os.Open(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			return ErrFileNotFound
		}
		return err
	}
	defer f.Close() //nolint:errcheck

	stat, err := f.Stat()
	if err != nil {
		return err
	}

	if cacheControl != "" {
		c.w.Header().Set(HeaderCacheControl, cacheControl)
	}

	http.ServeContent(c.w, c.r, stat.Name(), stat.ModTime(), f)
	c.written = true

	return nil
}

func browseDir(c *Ctx, urlPath, dirPath string) error {
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return err
	}

	c.w.Header().Set(HeaderContentType, "text/html; charset=utf-8")
	c.w.WriteHeader(200)
	c.written = true

	bw := browseWriter{w: c.w}
	bw.write("<!doctype html><html><head><meta charset=utf-8>")
	bw.write("<title>Index of " + urlPath + "</title>")
	bw.write("<style>body{font-family:monospace;padding:1rem}a{display:block;margin:.25rem 0}</style>")
	bw.write("</head><body><h1>Index of " + urlPath + "</h1><hr>")

	if urlPath != "/" {
		lastSlash := strings.LastIndexByte(urlPath, '/')
		parent := "/"
		if lastSlash > 0 {
			parent = urlPath[:lastSlash]
		}
		bw.write(`<a href="` + parent + `">../</a>`)
	}

	for _, entry := range entries {
		name := entry.Name()
		href := strings.TrimRight(urlPath, "/") + "/" + name
		if entry.IsDir() {
			name += "/"
		}
		bw.write(`<a href="` + href + `">` + name + `</a>`)
	}

	bw.write("<hr></body></html>")
	return nil
}

type browseWriter struct {
	w http.ResponseWriter
}

func (bw browseWriter) write(s string) {
	//nolint:errcheck
	_, _ = bw.w.Write([]byte(s))
}
