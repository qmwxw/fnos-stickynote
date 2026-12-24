package middleware

import (
	"compress/gzip"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

const minGzipBytes = 512

var gzipExcludedPaths = []string{
	"/api/backup/download",
	"/api/sync/snapshot/",
	"/api/sync/payload/",
}

var gzipBinaryExts = []string{
	".png", ".jpg", ".jpeg", ".gif", ".webp", ".ico", ".snbak",
	".zip", ".gz", ".tar", ".7z", ".rar",
	".pdf", ".mp3", ".mp4", ".mov", ".webm", ".m4a", ".wav", ".ogg", ".flac", ".aac",
	".woff", ".woff2", ".ttf", ".otf", ".eot",
}

// Gzip 只压缩 GET 的文本/JSON/JS/CSS 等响应，并保证 HTTP 语义正确：
//   - HEAD 不进入压缩分支，避免流式压缩器写出非法 Content-Length；
//   - Range / 206 响应原样透传，不破坏字节范围与 Content-Range；
//   - 已带 Content-Encoding 的响应不重复压缩；
//   - 所有可能随 Accept-Encoding 变化的响应都带 Vary: Accept-Encoding，
//     即使本次未压缩（如客户端只接受 br 或带 Range）。
func Gzip(level int) gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Request.Header
		method := c.Request.Method
		path := c.Request.URL.Path
		excluded := isGzipExcludedPath(path) || isGzipBinaryPath(path)
		if (method == http.MethodGet || method == http.MethodHead) && !excluded {
			addVary(c.Writer.Header())
		}
		if method != http.MethodGet || excluded || h.Get("Range") != "" || !acceptsGzip(h.Get("Accept-Encoding")) {
			c.Next()
			return
		}
		gw := &gzipWriter{
			ResponseWriter: c.Writer,
			level:          level,
			header:         c.Writer.Header(),
		}
		c.Writer = gw
		defer func() {
			if gw.gz != nil {
				_ = gw.gz.Close()
			}
			c.Writer = gw.ResponseWriter
		}()
		c.Next()
	}
}

type gzipWriter struct {
	gin.ResponseWriter
	level       int
	header      http.Header
	gz          *gzip.Writer
	bodySeen    bool
	decided     bool
	compressing bool
}

func (w *gzipWriter) WriteHeader(code int) {
	w.ResponseWriter.WriteHeader(code)
}

func (w *gzipWriter) WriteHeaderNow() {
	if w.ResponseWriter.Written() {
		return
	}
	w.decide()
	w.ResponseWriter.WriteHeaderNow()
}

func (w *gzipWriter) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	w.bodySeen = true
	w.WriteHeaderNow()
	if w.compressing {
		return w.gz.Write(p)
	}
	return w.ResponseWriter.Write(p)
}

func (w *gzipWriter) WriteString(s string) (int, error) {
	if len(s) == 0 {
		return 0, nil
	}
	w.bodySeen = true
	w.WriteHeaderNow()
	if w.compressing {
		return w.gz.Write([]byte(s))
	}
	return w.ResponseWriter.WriteString(s)
}

func (w *gzipWriter) Flush() {
	w.bodySeen = true
	w.WriteHeaderNow()
	if w.compressing && w.gz != nil {
		_ = w.gz.Flush()
	}
	w.ResponseWriter.Flush()
}

func (w *gzipWriter) decide() {
	if w.decided {
		return
	}
	w.decided = true
	status := w.ResponseWriter.Status()
	contentType := strings.ToLower(w.header.Get("Content-Type"))
	compressible := isCompressibleContentType(contentType)
	if compressible {
		addVary(w.header)
	}
	if !w.bodySeen || status != http.StatusOK || !compressible {
		return
	}
	if w.header.Get("Content-Encoding") != "" {
		return
	}
	if strings.Contains(strings.ToLower(w.header.Get("Cache-Control")), "no-transform") {
		return
	}
	if cl := strings.TrimSpace(w.header.Get("Content-Length")); cl != "" {
		if n, err := strconv.Atoi(cl); err == nil && n >= 0 && n < minGzipBytes {
			return
		}
	}
	w.header.Set("Content-Encoding", "gzip")
	w.header.Del("Content-Length")
	addVary(w.header)
	gz, err := gzip.NewWriterLevel(w.ResponseWriter, w.level)
	if err != nil {
		w.header.Del("Content-Encoding")
		return
	}
	w.gz = gz
	w.compressing = true
}

func acceptsGzip(header string) bool {
	if strings.TrimSpace(header) == "" {
		return false
	}
	gzipQ := -1.0
	wildQ := -1.0
	for _, part := range strings.Split(header, ",") {
		fields := strings.Split(strings.TrimSpace(part), ";")
		enc := strings.ToLower(strings.TrimSpace(fields[0]))
		if enc == "" {
			continue
		}
		q := 1.0
		for _, f := range fields[1:] {
			kv := strings.SplitN(strings.TrimSpace(f), "=", 2)
			if len(kv) == 2 && strings.EqualFold(strings.TrimSpace(kv[0]), "q") {
				if v, err := strconv.ParseFloat(strings.TrimSpace(kv[1]), 64); err == nil {
					q = v
				}
			}
		}
		switch enc {
		case "gzip", "x-gzip":
			if q > gzipQ {
				gzipQ = q
			}
		case "*":
			if q > wildQ {
				wildQ = q
			}
		}
	}
	if gzipQ >= 0 {
		return gzipQ > 0
	}
	return wildQ > 0
}

func addVary(h http.Header) {
	for _, v := range h.Values("Vary") {
		for _, field := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(field), "Accept-Encoding") {
				return
			}
		}
	}
	h.Add("Vary", "Accept-Encoding")
}

func isCompressibleContentType(ct string) bool {
	if ct == "" {
		return false
	}
	if idx := strings.Index(ct, ";"); idx >= 0 {
		ct = strings.TrimSpace(ct[:idx])
	}
	if ct == "text/event-stream" {
		return false
	}
	if strings.HasPrefix(ct, "text/") {
		return true
	}
	switch ct {
	case "application/json", "application/javascript", "application/x-javascript",
		"application/xml", "application/xhtml+xml", "application/manifest+json",
		"application/wasm", "image/svg+xml":
		return true
	}
	return strings.HasSuffix(ct, "+json") || strings.HasSuffix(ct, "+xml")
}

func isGzipExcludedPath(path string) bool {
	for _, p := range gzipExcludedPaths {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	return false
}

func isGzipBinaryPath(path string) bool {
	lower := strings.ToLower(path)
	for _, ext := range gzipBinaryExts {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}
