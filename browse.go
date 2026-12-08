package fancyindex

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

const appPrefix = "/.fancyindex"

//go:embed frontend/index.html frontend/assets/*
var frontend embed.FS

// Mount serves a local directory at its absolute path.
type Mount struct {
	Path  string     `yaml:"path"`
	Rules []AuthRule `yaml:"rules"`
}

func (m Mount) prefix() string {
	if len(m.Path) <= 2 {
		return m.Path
	}
	return strings.TrimSuffix(m.Path, "/")
}

type mount struct {
	prefix   string
	root     string
	realRoot string
	rootInfo fs.FileInfo
}

// FileServer serves read-only directory mounts and the embedded browser.
type FileServer struct {
	mounts    []mount
	authRules []directoryRule
	assets    http.Handler
	index     []byte
}

// NewFileServer serves local directories at their paths and configures
// directory authorization. The most specific mount wins, and authorization
// rules grant access to their path and its descendants.
func NewFileServer(mounts []Mount, auth AuthConfig) (*FileServer, error) {
	if len(mounts) == 0 {
		return nil, errors.New("at least one mount is required")
	}
	server := &FileServer{}
	seen := make(map[string]bool)
	for i, entry := range mounts {
		if entry.Path == "" {
			return nil, fmt.Errorf("mounts[%d].path is required", i)
		}
		prefix := entry.prefix()
		if !server.validPath(prefix) || server.isApplicationPath(prefix) || strings.ContainsAny(prefix, "\\?#") {
			return nil, fmt.Errorf("invalid mount path %q", entry.Path)
		}
		if seen[prefix] {
			return nil, fmt.Errorf("duplicate mount prefix %q", prefix)
		}
		seen[prefix] = true
		abs, err := filepath.Abs(filepath.FromSlash(prefix))
		if err != nil {
			return nil, fmt.Errorf("mount %q: %w", prefix, err)
		}
		realRoot, err := filepath.EvalSymlinks(abs)
		if err != nil {
			return nil, fmt.Errorf("mount %q: %w", prefix, err)
		}
		root, err := os.OpenRoot(realRoot)
		if err != nil {
			return nil, fmt.Errorf("mount %q: %w", prefix, err)
		}
		info, err := root.Stat(".")
		root.Close()
		if err != nil {
			return nil, fmt.Errorf("mount %q: %w", prefix, err)
		}
		server.mounts = append(server.mounts, mount{prefix: prefix, root: abs, realRoot: realRoot, rootInfo: info})
	}
	slices.SortFunc(server.mounts, func(a, b mount) int { return len(b.prefix) - len(a.prefix) })
	if err := server.configureAuthorization(mounts, auth); err != nil {
		return nil, err
	}

	assets, err := fs.Sub(frontend, "frontend")
	if err != nil {
		return nil, err
	}
	server.index, err = fs.ReadFile(assets, "index.html")
	if err != nil {
		return nil, err
	}
	server.assets = http.StripPrefix(appPrefix, http.FileServerFS(assets))
	return server, nil
}

func (f *FileServer) validPath(name string) bool {
	if !strings.HasPrefix(name, "/") || strings.ContainsRune(name, '\\') || strings.ContainsFunc(name, unicode.IsControl) {
		return false
	}
	return name == "/" || fs.ValidPath(name[1:]) && path.Clean(name) == name
}

func (f *FileServer) pathURL(name string) string {
	return (&url.URL{Path: name}).EscapedPath()
}

func (f *FileServer) isApplicationPath(name string) bool {
	return f.withinPath(name, appPrefix)
}

func (f *FileServer) withinPath(name, prefix string) bool {
	return name == prefix || strings.HasPrefix(name, strings.TrimSuffix(prefix, "/")+"/")
}

func (f *FileServer) findMount(name string) (mount, string, bool) {
	for _, m := range f.mounts {
		if after, ok := strings.CutPrefix(name, strings.TrimSuffix(m.prefix, "/")+"/"); ok && after != "" {
			return m, after, true
		}
		if name == m.prefix {
			return m, ".", true
		}
	}
	return mount{}, "", false
}

func (f *FileServer) mountChildren(name string) map[string]bool {
	children := make(map[string]bool)
	prefix := strings.TrimSuffix(name, "/") + "/"
	for _, m := range f.mounts {
		if child, ok := strings.CutPrefix(m.prefix, prefix); ok && child != "" {
			component, _, _ := strings.Cut(child, "/")
			children[component] = true
		}
	}
	return children
}

// ServeHTTP serves directory pages, embedded assets, and file content.
func (f *FileServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	name := r.URL.Path
	if len(name) > 2 {
		name = strings.TrimSuffix(name, "/")
	}
	if !f.validPath(name) || strings.Contains(strings.ToLower(r.URL.RawPath), "%2f") {
		http.NotFound(w, r)
		return
	}

	switch name {
	case appPrefix + "/api/list", appPrefix + "/api/content":
		target := r.URL.Query().Get("path")
		if !f.validPath(target) || f.isApplicationPath(target) {
			http.Error(w, "Invalid path", http.StatusBadRequest)
			return
		}
		f.servePath(w, r, target, path.Base(name))
	default:
		if f.isApplicationPath(name) {
			if strings.HasPrefix(name, appPrefix+"/assets/") && !strings.Contains(strings.TrimPrefix(name, appPrefix+"/assets/"), "/") && r.URL.Path == name {
				w.Header().Set("Cache-Control", "no-cache")
				f.assets.ServeHTTP(w, r)
				return
			}
			http.NotFound(w, r)
			return
		}
		endpoint := ""
		if r.URL.Query().Get("list") == "1" {
			endpoint = "list"
		}
		f.servePath(w, r, name, endpoint)
	}
}

func (f *FileServer) servePath(w http.ResponseWriter, r *http.Request, name, endpoint string) {
	if !f.authorize(w, r, name) {
		return
	}
	children := f.mountChildren(name)
	m, relative, found := f.findMount(name)
	if !found {
		f.serveVirtualDirectory(w, r, name, endpoint, children)
		return
	}
	root, err := m.openRoot()
	if err != nil {
		f.sendFileError(w, r, err)
		return
	}
	defer root.Close()
	resolved, err := f.resolvePath(m, root, relative)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) && len(children) > 0 {
			f.serveVirtualDirectory(w, r, name, endpoint, children)
		} else {
			f.sendFileError(w, r, err)
		}
		return
	}
	defer resolved.close()

	rules, err := f.linkRules(m, resolved)
	if err != nil {
		f.sendFileError(w, r, err)
		return
	}
	if !f.authorizeLinks(w, r, rules) {
		return
	}

	if !resolved.info.IsDir() && len(children) > 0 {
		f.serveVirtualDirectory(w, r, name, endpoint, children)
		return
	}
	if resolved.info.IsDir() {
		switch endpoint {
		case "":
			f.serveIndex(w, r, name)
		case "list":
			dir, err := f.openDirectory(resolved.parent(), resolved.name, resolved.info)
			if err != nil {
				f.sendFileError(w, r, err)
				return
			}
			defer dir.Close()
			entries, err := f.directoryEntries(r, m, root, dir, resolved.relative)
			if err != nil {
				f.sendFileError(w, r, err)
				return
			}
			f.serveListing(w, r, name, entries, children)
		default:
			http.NotFound(w, r)
		}
		return
	}
	if !resolved.info.Mode().IsRegular() || endpoint == "list" || strings.HasSuffix(r.URL.Path, "/") {
		http.NotFound(w, r)
		return
	}
	f.serveFile(w, r, resolved.parent(), resolved.name, path.Base(name), endpoint, resolved.info)
}

func (f *FileServer) serveVirtualDirectory(w http.ResponseWriter, r *http.Request, name, endpoint string, children map[string]bool) {
	if len(children) == 0 {
		http.NotFound(w, r)
		return
	}
	switch endpoint {
	case "":
		f.serveIndex(w, r, name)
	case "list":
		f.serveListing(w, r, name, nil, children)
	default:
		http.NotFound(w, r)
	}
}

func (f *FileServer) serveIndex(w http.ResponseWriter, r *http.Request, name string) {
	w.Header().Set("Cache-Control", "private, no-cache")
	if name != "/" && r.URL.Path == name {
		// Resolve the redirect against the browser URL to preserve the proxy prefix.
		target := "./" + url.PathEscape(path.Base(name)) + "/"
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		w.Header().Set("Location", target)
		w.WriteHeader(http.StatusMovedPermanently)
		return
	}
	index := f.index
	if name != "/" {
		// Walk back to the application root without leaving the proxy prefix.
		assetPath := strings.Repeat("../", strings.Count(name, "/")) + appPrefix[1:] + "/assets/"
		index = bytes.ReplaceAll(index, []byte("./"+appPrefix[1:]+"/assets/"), []byte(assetPath))
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; base-uri 'none'; object-src 'none'; frame-ancestors 'none'")
	w.Header().Set("Content-Length", fmt.Sprint(len(index)))
	if r.Method == http.MethodGet {
		_, _ = w.Write(index)
	}
}

func (f *FileServer) sendFileError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, fs.ErrPermission) {
		http.Error(w, "Permission denied", http.StatusForbidden)
	} else {
		http.NotFound(w, r)
	}
}
