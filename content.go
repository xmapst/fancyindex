package fancyindex

import (
	"fmt"
	"mime"
	"net/http"
	"os"
	"path"
	"strings"
)

var mediaContentTypes = map[string]string{
	".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".jfif": "image/jpeg",
	".png": "image/png", ".gif": "image/gif", ".webp": "image/webp",
	".avif": "image/avif", ".bmp": "image/bmp", ".ico": "image/x-icon",
	".svg": "image/svg+xml",
	".mp3": "audio/mpeg", ".wav": "audio/wav", ".ogg": "audio/ogg",
	".oga": "audio/ogg", ".opus": "audio/ogg", ".m4a": "audio/mp4",
	".aac": "audio/aac", ".flac": "audio/flac",
	".mp4": "video/mp4", ".m4v": "video/mp4", ".mov": "video/quicktime",
	".webm": "video/webm", ".ogv": "video/ogg",
	".pdf": "application/pdf",
}

func (f *FileServer) fileContentType(name string) string {
	name = strings.ToLower(name)
	ext := path.Ext(name)
	if contentType, ok := mediaContentTypes[ext]; ok {
		return contentType
	}
	switch ext {
	case ".md", ".markdown", ".txt", ".log", ".csv", ".tsv", ".json", ".xml", ".yaml", ".yml", ".toml", ".ini",
		".conf", ".cfg", ".env", ".properties", ".html", ".htm", ".css", ".js", ".mjs", ".ts",
		".jsx", ".tsx", ".vue", ".go", ".py", ".java", ".kt", ".c", ".h", ".cpp", ".hpp", ".cs",
		".rs", ".rb", ".php", ".lua", ".swift", ".sh", ".bash", ".zsh", ".ps1", ".bat", ".sql",
		".diff", ".patch", ".gitignore", ".mod", ".sum":
		return "text/plain; charset=utf-8"
	}
	switch name {
	case "dockerfile", "makefile", "readme", "license":
		return "text/plain; charset=utf-8"
	}
	return "application/octet-stream"
}

func (f *FileServer) serveFile(w http.ResponseWriter, r *http.Request, root *os.Root, local, name, endpoint string, expected os.FileInfo) {
	file, err := root.Open(local)
	if err != nil {
		f.sendFileError(w, r, err)
		return
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || !os.SameFile(expected, info) {
		f.sendFileError(w, r, err)
		return
	}
	if !f.authorizeHardlinks(w, r, file, info) {
		return
	}
	contentType := f.fileContentType(name)
	attachment := contentType == "application/octet-stream" || r.URL.Query().Get("download") == "1" ||
		(endpoint == "" && contentType == "image/svg+xml")

	if attachment {
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
		contentType = "application/octet-stream"
	}
	if contentType == "image/svg+xml" {
		w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "private, no-cache, no-transform")
	w.Header().Set("ETag", fmt.Sprintf(`"%x-%x"`, info.ModTime().UnixNano(), info.Size()))
	http.ServeContent(w, r, name, info.ModTime(), file)
}
