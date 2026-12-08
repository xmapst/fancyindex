package fancyindex

import (
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

const maxLinkHops = 40

func (m mount) openRoot() (*os.Root, error) {
	root, err := os.OpenRoot(m.realRoot)
	if err != nil {
		return nil, err
	}
	info, err := root.Stat(".")
	if err == nil && !os.SameFile(m.rootInfo, info) {
		err = fs.ErrNotExist
	}
	if err != nil {
		root.Close()
		return nil, err
	}
	return root, nil
}

type resolvedPath struct {
	roots    []*os.Root
	names    []string
	relative string
	name     string
	info     os.FileInfo
	links    []string
}

func (p *resolvedPath) close() {
	for _, root := range p.roots[1:] {
		root.Close()
	}
}

func (p *resolvedPath) pop() {
	p.parent().Close()
	p.roots = p.roots[:len(p.roots)-1]
	p.names = p.names[:len(p.names)-1]
}

func (p *resolvedPath) parent() *os.Root {
	return p.roots[len(p.roots)-1]
}

func (f *FileServer) resolvePath(m mount, root *os.Root, relative string) (*resolvedPath, error) {
	local, err := filepath.Localize(relative)
	if err != nil {
		return nil, fs.ErrNotExist
	}
	result := &resolvedPath{roots: []*os.Root{root}}
	if err := f.walkPath(m, result, local); err != nil {
		result.close()
		return nil, err
	}
	return result, nil
}

func (f *FileServer) walkPath(m mount, result *resolvedPath, local string) error {
	separator := string(filepath.Separator)
	pending := strings.Split(local, separator)
	for len(pending) > 0 {
		name := pending[0]
		pending = pending[1:]
		if name == ".." {
			if len(result.names) == 0 {
				return fs.ErrNotExist
			}
			result.pop()
			continue
		}
		if name == "" || name == "." {
			continue
		}

		parent := result.parent()
		info, err := f.statExactEntry(parent, name)
		if err != nil {
			return err
		}
		relative := result.join(name)
		if info.Mode()&fs.ModeSymlink != 0 {
			if len(result.links) == maxLinkHops {
				return fs.ErrNotExist
			}
			result.links = append(result.links, relative)
			target, err := parent.Readlink(name)
			if err != nil {
				return err
			}
			target = filepath.FromSlash(target)
			if filepath.IsAbs(target) {
				target, err = m.relativeLink(target)
				if err != nil {
					return err
				}
				for len(result.names) > 0 {
					result.pop()
				}
			} else if filepath.VolumeName(target) != "" || strings.HasPrefix(target, separator) {
				return fs.ErrNotExist
			}
			pending = append(strings.Split(target, separator), pending...)
			continue
		}
		if len(pending) == 0 {
			result.relative, result.name, result.info = relative, name, info
			return nil
		}
		dir, err := f.openDirectory(parent, name, info)
		if err != nil {
			return err
		}
		result.roots = append(result.roots, dir)
		result.names = append(result.names, name)
	}
	info, err := result.parent().Stat(".")
	if err != nil {
		return err
	}
	result.relative, result.name, result.info = result.join("."), ".", info
	return nil
}

func (p *resolvedPath) join(name string) string {
	relative := path.Join(strings.Join(p.names, "/"), name)
	if relative == "" {
		return "."
	}
	return relative
}

func (m mount) relativeLink(target string) (string, error) {
	separator := string(filepath.Separator)
	for _, root := range []string{m.root, m.realRoot} {
		if target == root {
			return ".", nil
		}
		if relative, ok := strings.CutPrefix(target, strings.TrimSuffix(root, separator)+separator); ok {
			return relative, nil
		}
	}
	return "", fs.ErrNotExist
}

func (m mount) urlPath(relative string) string {
	return path.Join(m.prefix, relative)
}

func (f *FileServer) linkRules(m mount, resolved *resolvedPath) ([]*directoryRule, error) {
	if len(resolved.links) == 0 && (len(f.authRules) == 0 || len(f.mounts) == 1) {
		return nil, nil
	}
	paths := append(slices.Clone(resolved.links), resolved.relative)
	var rules []*directoryRule
	for _, relative := range paths {
		name := m.urlPath(relative)
		target, _, ok := f.findMount(name)
		if !ok || target.prefix != m.prefix || f.isApplicationPath(name) {
			return nil, fs.ErrNotExist
		}
		if rule := f.ruleFor(name); rule != nil && !slices.Contains(rules, rule) {
			rules = append(rules, rule)
		}
		local := filepath.Join(m.realRoot, filepath.FromSlash(relative))
		for _, alias := range f.mounts {
			if alias.prefix == m.prefix {
				continue
			}
			other, err := filepath.Rel(alias.realRoot, local)
			if err != nil || !filepath.IsLocal(other) {
				continue
			}
			aliasName := alias.urlPath(filepath.ToSlash(other))
			owner, _, ok := f.findMount(aliasName)
			if !ok || owner.prefix != alias.prefix || f.isApplicationPath(aliasName) {
				continue
			}
			if rule := f.ruleFor(aliasName); rule != nil && !slices.Contains(rules, rule) {
				rules = append(rules, rule)
			}
		}
	}
	return rules, nil
}

func (f *FileServer) openDirectory(parent *os.Root, name string, expected os.FileInfo) (*os.Root, error) {
	if !expected.IsDir() {
		return nil, fs.ErrNotExist
	}
	dir, err := parent.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	actual, err := dir.Stat(".")
	if err == nil && !os.SameFile(expected, actual) {
		err = fs.ErrNotExist
	}
	if err != nil {
		dir.Close()
		return nil, err
	}
	return dir, nil
}

func (f *FileServer) statExactEntry(parent *os.Root, name string) (os.FileInfo, error) {
	info, err := parent.Lstat(name)
	if err != nil || len(f.authRules) == 0 {
		return info, err
	}
	dir, err := parent.Open(".")
	if err != nil {
		return nil, err
	}
	defer dir.Close()

	// Reject alternative spellings that could bypass a URL rule on case-insensitive filesystems.
	for {
		names, err := dir.Readdirnames(128)
		if slices.Contains(names, name) {
			return info, nil
		}
		if err == io.EOF {
			return nil, fs.ErrNotExist
		}
		if err != nil {
			return nil, err
		}
	}
}

func (f *FileServer) authorizeLinks(w http.ResponseWriter, r *http.Request, rules []*directoryRule) bool {
	for _, rule := range rules {
		w.Header().Set("Vary", "Authorization")
		if !rule.accepts(r) {
			f.challenge(w, rule)
			return false
		}
	}
	return true
}

func (f *FileServer) linkInfo(r *http.Request, m mount, root *os.Root, relative string) (os.FileInfo, error) {
	resolved, err := f.resolvePath(m, root, relative)
	if err != nil {
		return nil, err
	}
	defer resolved.close()

	rules, err := f.linkRules(m, resolved)
	if err != nil {
		return nil, err
	}
	for _, rule := range rules {
		if !rule.accepts(r) {
			return nil, fs.ErrPermission
		}
	}
	return resolved.info, nil
}
