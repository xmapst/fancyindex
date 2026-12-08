package fancyindex

import (
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/charlievieth/fastwalk"
)

type hardlinkDenied struct {
	rule *directoryRule
}

func (e *hardlinkDenied) Error() string {
	return "file has a hard link in a protected directory"
}

func (f *FileServer) authorizeHardlinks(w http.ResponseWriter, r *http.Request, file *os.File, info fs.FileInfo) bool {
	if len(f.authRules) == 0 || !f.hasMultipleLinks(file, info) {
		return true
	}

	denied := make(map[*directoryRule]bool)
	for i := range f.authRules {
		rule := &f.authRules[i]
		if !rule.accepts(r) {
			denied[rule] = true
		}
	}
	if len(denied) == 0 {
		return true
	}

	w.Header().Set("Vary", "Authorization")
	for _, m := range f.mounts {
		err := f.checkHardlinks(r, m, info, denied)
		if err == nil {
			continue
		}
		if violation, ok := errors.AsType[*hardlinkDenied](err); ok {
			f.challenge(w, violation.rule)
		} else if r.Context().Err() == nil {
			w.Header().Set("Cache-Control", "no-store")
			http.Error(w, "Could not verify file permissions", http.StatusForbidden)
		}
		return false
	}
	return true
}

func (f *FileServer) checkHardlinks(r *http.Request, m mount, info fs.FileInfo, denied map[*directoryRule]bool) error {
	if !f.mayHaveProtectedFiles(m.prefix, denied) {
		return nil
	}
	return fastwalk.Walk(&fastwalk.Config{NumWorkers: 4}, m.realRoot, func(filename string, entry fs.DirEntry, err error) error {
		if cancelled := r.Context().Err(); cancelled != nil {
			return cancelled
		}
		if err != nil {
			return err
		}
		if filename == m.realRoot {
			rootInfo, err := entry.Info()
			if err != nil {
				return err
			}
			if !os.SameFile(m.rootInfo, rootInfo) {
				return fs.ErrNotExist
			}
		}
		relative, err := filepath.Rel(m.realRoot, filename)
		if err != nil {
			return err
		}
		name := m.urlPath(filepath.ToSlash(relative))
		target, _, ok := f.findMount(name)
		if !ok || target.prefix != m.prefix || f.isApplicationPath(name) {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			if !f.mayHaveProtectedFiles(name, denied) {
				return fs.SkipDir
			}
			return nil
		}
		rule := f.ruleFor(name)
		if !denied[rule] || !entry.Type().IsRegular() {
			return nil
		}
		other, err := entry.Info()
		if err != nil {
			// A concurrently removed entry is no longer an accessible alias.
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if os.SameFile(info, other) {
			return &hardlinkDenied{rule: rule}
		}
		return nil
	})
}

func (f *FileServer) mayHaveProtectedFiles(name string, denied map[*directoryRule]bool) bool {
	if denied[f.ruleFor(name)] {
		return true
	}
	prefix := strings.TrimSuffix(name, "/") + "/"
	for rule := range denied {
		if strings.HasPrefix(rule.prefix, prefix) {
			return true
		}
	}
	return false
}
