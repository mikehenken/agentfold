package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const fileReadCap = 200 * 1024

type DirEntry struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Project bool   `json:"project,omitempty"`
	File    bool   `json:"file,omitempty"`
}

type DirList struct {
	Path   string     `json:"path"`
	Parent string     `json:"parent"`
	Dirs   []DirEntry `json:"dirs"`
	Files  []DirEntry `json:"files,omitempty"`
}

type FileBody struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	Text      string `json:"text"`
	Truncated bool   `json:"truncated,omitempty"`
}

func browseRoots() []string {
	var roots []string
	add := func(p string) {
		if p == "" {
			return
		}
		p = filepath.Clean(p)
		st, err := os.Stat(p)
		if err != nil || !st.IsDir() {
			return
		}
		for _, have := range roots {
			if have == p {
				return
			}
		}
		roots = append(roots, p)
	}
	if h, err := os.UserHomeDir(); err == nil {
		add(h)
	}
	add("/data/data/com.termux/files/home")
	add("/home")
	return roots
}

func defaultBrowse() string {
	for _, c := range []string{
		"/data/data/com.termux/files/home/code",
		filepath.Join(os.Getenv("HOME"), "code"),
	} {
		if c == "" {
			continue
		}
		if st, err := os.Stat(c); err == nil && st.IsDir() && pathAllowed(c) {
			return filepath.Clean(c)
		}
	}
	roots := browseRoots()
	if len(roots) > 0 {
		return roots[0]
	}
	return "/"
}

func pathAllowed(path string) bool {
	path = filepath.Clean(path)
	for _, root := range browseRoots() {
		if path == root || strings.HasPrefix(path, root+string(os.PathSeparator)) {
			return true
		}
	}
	return false
}

// openAllowed accepts a path under the browse roots and rejects a symlink that leaves them.
func openAllowed(path string) (string, error) {
	path = filepath.Clean(strings.TrimSpace(path))
	if path == "" || !pathAllowed(path) {
		return "", fmt.Errorf("path not allowed")
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	resolved = filepath.Clean(resolved)
	if !pathAllowed(resolved) {
		return "", fmt.Errorf("path not allowed")
	}
	return resolved, nil
}

func listDirs(path string) (DirList, error) {
	if strings.TrimSpace(path) == "" {
		path = defaultBrowse()
	}
	path = filepath.Clean(path)
	if !pathAllowed(path) {
		path = defaultBrowse()
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		resolved = filepath.Clean(resolved)
		if pathAllowed(resolved) {
			path = resolved
		} else {
			path = defaultBrowse()
		}
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return DirList{}, err
	}
	var dirs []DirEntry
	var files []DirEntry
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		full := filepath.Join(path, name)
		if e.IsDir() {
			dirs = append(dirs, DirEntry{Name: name, Path: full, Project: isProject(full)})
			continue
		}
		files = append(files, DirEntry{Name: name, Path: full, File: true})
	}
	sort.Slice(dirs, func(i, j int) bool {
		if dirs[i].Project != dirs[j].Project {
			return dirs[i].Project
		}
		return strings.ToLower(dirs[i].Name) < strings.ToLower(dirs[j].Name)
	})
	sort.Slice(files, func(i, j int) bool {
		return strings.ToLower(files[i].Name) < strings.ToLower(files[j].Name)
	})
	parent := ""
	up := filepath.Dir(path)
	if up != path && pathAllowed(up) {
		parent = up
	}
	return DirList{Path: path, Parent: parent, Dirs: dirs, Files: files}, nil
}

func readFileText(path string) (FileBody, error) {
	resolved, err := openAllowed(path)
	if err != nil {
		return FileBody{}, err
	}
	st, err := os.Stat(resolved)
	if err != nil {
		return FileBody{}, err
	}
	if st.IsDir() {
		return FileBody{}, fmt.Errorf("not a file")
	}
	f, err := os.Open(resolved)
	if err != nil {
		return FileBody{}, err
	}
	defer f.Close()
	buf := make([]byte, fileReadCap+1)
	n, err := io.ReadFull(f, buf)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return FileBody{}, err
	}
	head := n
	if head > 512 {
		head = 512
	}
	if bytes.IndexByte(buf[:head], 0) >= 0 {
		return FileBody{}, fmt.Errorf("can't preview this file")
	}
	truncated := n > fileReadCap
	if truncated {
		n = fileReadCap
	}
	return FileBody{Path: resolved, Name: filepath.Base(resolved), Text: string(buf[:n]), Truncated: truncated}, nil
}

func readImage(path string) (string, string, error) {
	resolved, err := openAllowed(path)
	if err != nil {
		return "", "", err
	}
	ext := strings.ToLower(filepath.Ext(resolved))
	mime := map[string]string{
		".png":  "image/png",
		".jpg":  "image/jpeg",
		".jpeg": "image/jpeg",
		".webp": "image/webp",
		".gif":  "image/gif",
	}[ext]
	if mime == "" {
		return "", "", fmt.Errorf("not an image")
	}
	st, err := os.Stat(resolved)
	if err != nil {
		return "", "", err
	}
	if st.IsDir() || st.Size() > 1_500_000 {
		return "", "", fmt.Errorf("image is too large")
	}
	raw, err := os.ReadFile(resolved)
	if err != nil {
		return "", "", err
	}
	return mime, base64.StdEncoding.EncodeToString(raw), nil
}

func isProject(dir string) bool {
	for _, marker := range []string{".git", "go.mod", "package.json", "settings.gradle.kts", "pubspec.yaml", "Cargo.toml", "pyproject.toml"} {
		if _, err := os.Stat(filepath.Join(dir, marker)); err == nil {
			return true
		}
	}
	return false
}
