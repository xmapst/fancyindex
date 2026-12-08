package fancyindex

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	defaultPageSize = 50
	maxPageSize     = 200
)

type entry struct {
	Name     string     `json:"name"`
	Path     string     `json:"path"`
	URL      string     `json:"url"`
	IsDir    bool       `json:"is_dir"`
	Size     int64      `json:"size"`
	ModTime  *time.Time `json:"mod_time,omitempty"`
	Content  string     `json:"content,omitempty"`
	Download string     `json:"download,omitempty"`
}

type listing struct {
	Path    string  `json:"path"`
	Items   []entry `json:"items"`
	Total   int     `json:"total"`
	Offset  int     `json:"offset"`
	Sort    string  `json:"sort"`
	Order   string  `json:"order"`
	NumDirs int     `json:"num_dirs"`
}

func (f *FileServer) directoryEntries(r *http.Request, m mount, root, dir *os.Root, relative string) ([]entry, error) {
	files, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		return nil, err
	}
	entries := make([]entry, 0, len(files))
	for _, file := range files {
		if !f.validPath("/" + file.Name()) {
			continue
		}
		var info fs.FileInfo
		var err error
		if file.Type()&fs.ModeSymlink != 0 {
			info, err = f.linkInfo(r, m, root, path.Join(relative, file.Name()))
		} else {
			info, err = file.Info()
		}
		if err != nil || !info.IsDir() && !info.Mode().IsRegular() {
			continue
		}
		modified := info.ModTime().UTC()
		item := entry{Name: file.Name(), IsDir: info.IsDir(), ModTime: &modified}
		if !item.IsDir {
			item.Size = info.Size()
		}
		entries = append(entries, item)
	}
	return entries, nil
}

func (f *FileServer) serveListing(w http.ResponseWriter, r *http.Request, name string, files []entry, children map[string]bool) {
	query := r.URL.Query()
	filter := strings.ToLower(strings.TrimSpace(query.Get("q")))
	items := make([]entry, 0, len(files)+len(children))
	for _, item := range files {
		if !children[item.Name] && !(name == "/" && item.Name == appPrefix[1:]) &&
			strings.Contains(strings.ToLower(item.Name), filter) {
			items = append(items, item)
		}
	}
	for child := range children {
		if strings.Contains(strings.ToLower(child), filter) {
			items = append(items, entry{Name: child, IsDir: true})
		}
	}
	numDirs := 0
	for i := range items {
		item := &items[i]
		item.Path = path.Join(name, item.Name)
		item.URL = f.pathURL(item.Path)
		if item.IsDir {
			item.URL += "/"
			numDirs++
		} else {
			item.Content = item.URL
			item.Download = item.URL + "?download=1"
		}
	}

	sortBy, order := query.Get("sort"), query.Get("order")
	switch sortBy {
	case "name", "size", "time":
	default:
		sortBy = "namedirfirst"
	}
	if order != "desc" {
		order = "asc"
	}
	slices.SortFunc(items, func(a, b entry) int {
		var result int
		switch sortBy {
		case "namedirfirst":
			result = f.compareDirectory(a, b)
		case "size":
			result = f.compareDirectory(a, b)
			if result == 0 {
				result = cmp.Compare(a.Size, b.Size)
			}
		case "time":
			var at, bt time.Time
			if a.ModTime != nil {
				at = *a.ModTime
			}
			if b.ModTime != nil {
				bt = *b.ModTime
			}
			result = at.Compare(bt)
		}
		if result == 0 {
			result = strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		}
		if result == 0 {
			result = strings.Compare(a.Name, b.Name)
		}
		if order == "desc" {
			return -result
		}
		return result
	})

	total := len(items)
	offset, _ := strconv.Atoi(query.Get("offset"))
	limit, err := strconv.ParseInt(query.Get("limit"), 10, 64)
	if errors.Is(err, strconv.ErrSyntax) || limit <= 0 {
		limit = defaultPageSize
	}
	offset = min(max(offset, 0), total)
	items = items[offset:]
	items = items[:min(len(items), int(min(limit, maxPageSize)))]

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodGet {
		_ = json.NewEncoder(w).Encode(listing{
			Path: name, Items: items, Total: total, Offset: offset, Sort: sortBy, Order: order, NumDirs: numDirs,
		})
	}
}

func (f *FileServer) compareDirectory(a, b entry) int {
	switch {
	case a.IsDir && !b.IsDir:
		return -1
	case !a.IsDir && b.IsDir:
		return 1
	default:
		return 0
	}
}
