package main

import (
	"bytes"
	"context"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Older builds counted a long file as fully deleted and fully added when the
// line diff was too big to compare. Those numbers are already stored. On read,
// a git working tree supplies the real diff. Otherwise the stored pair is only
// the old and new lengths, so the card shows how much the length changed.

func repairSessionCounts(sess *Session) {
	if sess == nil || !sessionHasInflated(sess) {
		return
	}
	var stats map[string][2]int
	if sess.Cwd != "" {
		if loaded, ok := cachedNumstat(sess.Cwd); ok {
			stats = loaded
		}
	}
	seen := map[string]bool{}
	changed := false
	for i := len(sess.Events) - 1; i >= 0; i-- {
		ed := sess.Events[i].Edit
		if !inflatedEdit(ed) {
			continue
		}
		cp := *ed
		cp.Lines = append([]DiffLine(nil), ed.Lines...)
		add, del, ok := 0, 0, false
		if len(stats) > 0 {
			add, del, ok = lookupStat(stats, sess.Cwd, cp.Path)
		}
		if ok && seen[cp.Path] {
			cp.Added, cp.Removed = 0, 0
		} else if ok {
			cp.Added, cp.Removed = add, del
			seen[cp.Path] = true
			if lines, pok := cachedPatch(sess.Cwd, cp.Path); pok && len(lines) > 0 {
				if len(lines) > 80 {
					extra := len(lines) - 80
					lines = append(lines[:80], DiffLine{Kind: "more", Text: itoa(extra) + " more lines"})
				}
				cp.Lines = lines
			}
		} else {
			cp.Added, cp.Removed = netCounts(cp.Added, cp.Removed)
		}
		sess.Events[i].Edit = &cp
		changed = true
	}
	if !changed {
		repairDiffFiles(sess, stats)
		return
	}
	syncDiffFiles(sess)
}

func netCounts(added, removed int) (int, int) {
	if added >= removed {
		return added - removed, 0
	}
	return 0, removed - added
}

func repairDiffFiles(sess *Session, stats map[string][2]int) {
	fixed := false
	files := append([]DiffFile(nil), sess.DiffFiles...)
	for i := range files {
		if !inflatedDiff(files[i]) {
			continue
		}
		add, del, ok := 0, 0, false
		if len(stats) > 0 {
			add, del, ok = lookupStat(stats, sess.Cwd, files[i].Path)
		}
		if ok {
			files[i].Added, files[i].Removed = add, del
		} else {
			files[i].Added, files[i].Removed = netCounts(files[i].Added, files[i].Removed)
		}
		fixed = true
	}
	if fixed {
		sess.DiffFiles = files
		stampDiffSummary(sess)
	}
}

func sessionHasInflated(sess *Session) bool {
	for _, ev := range sess.Events {
		if inflatedEdit(ev.Edit) {
			return true
		}
	}
	for _, f := range sess.DiffFiles {
		if inflatedDiff(f) {
			return true
		}
	}
	return false
}

func inflatedEdit(ed *FileEdit) bool {
	if ed == nil || ed.Status == "added" || ed.Status == "deleted" {
		return false
	}
	if ed.Added < 80 || ed.Removed < 80 {
		return false
	}
	dels, adds := 0, 0
	for _, ln := range ed.Lines {
		switch ln.Kind {
		case "del":
			dels++
		case "add":
			adds++
		}
	}
	return dels == 0 && adds > 0
}

func inflatedDiff(f DiffFile) bool {
	if f.Added < 80 || f.Removed < 80 {
		return false
	}
	dels := 0
	for _, line := range strings.Split(f.Patch, "\n") {
		if strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---") {
			dels++
		}
	}
	return dels == 0
}

func lookupStat(stats map[string][2]int, cwd, path string) (int, int, bool) {
	if len(stats) == 0 || path == "" {
		return 0, 0, false
	}
	if v, ok := stats[path]; ok {
		return v[0], v[1], true
	}
	rel := path
	if cwd != "" {
		if r, err := filepath.Rel(cwd, path); err == nil {
			rel = r
		}
	}
	if v, ok := stats[rel]; ok {
		return v[0], v[1], true
	}
	base := filepath.Base(path)
	var found [2]int
	n := 0
	for k, v := range stats {
		if k == base || strings.HasSuffix(k, "/"+base) {
			found = v
			n++
		}
	}
	if n == 1 {
		return found[0], found[1], true
	}
	return 0, 0, false
}

type repoDiff struct {
	at    time.Time
	stats map[string][2]int
	ok    bool
}

var (
	diffMu     sync.Mutex
	diffCache  = map[string]repoDiff{}
	patchMu    sync.Mutex
	patchCache = map[string]patchEntry{}
)

type patchEntry struct {
	at    time.Time
	lines []DiffLine
	ok    bool
}

// numstatHook, when set, replaces the git numstat lookup. Tests use it to
// prove a chat open does not ask git again. Production leaves it nil.
var numstatHook func(cwd string) (map[string][2]int, bool)

func cachedNumstat(cwd string) (map[string][2]int, bool) {
	if numstatHook != nil {
		return numstatHook(cwd)
	}
	diffMu.Lock()
	defer diffMu.Unlock()
	if e, ok := diffCache[cwd]; ok && time.Since(e.at) < 8*time.Second {
		return e.stats, e.ok
	}
	stats, ok := loadNumstat(cwd)
	diffCache[cwd] = repoDiff{at: time.Now(), stats: stats, ok: ok}
	return stats, ok
}

func loadNumstat(cwd string) (map[string][2]int, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", cwd, "diff", "--numstat", "HEAD")
	out, err := cmd.Output()
	if err != nil {
		return nil, false
	}
	stats := map[string][2]int{}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.SplitN(line, "\t", 3)
		if len(fields) != 3 {
			continue
		}
		add, errA := strconv.Atoi(fields[0])
		del, errD := strconv.Atoi(fields[1])
		if errA != nil || errD != nil {
			continue
		}
		stats[fields[2]] = [2]int{add, del}
	}
	return stats, true
}

func cachedPatch(cwd, path string) ([]DiffLine, bool) {
	key := cwd + "\x00" + path
	patchMu.Lock()
	defer patchMu.Unlock()
	if e, ok := patchCache[key]; ok && time.Since(e.at) < 8*time.Second {
		return e.lines, e.ok
	}
	lines, ok := loadPatch(cwd, path)
	patchCache[key] = patchEntry{at: time.Now(), lines: lines, ok: ok}
	return lines, ok
}

func loadPatch(cwd, path string) ([]DiffLine, bool) {
	rel := path
	if cwd != "" {
		if r, err := filepath.Rel(cwd, path); err == nil && !strings.HasPrefix(r, "..") {
			rel = r
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", cwd, "diff", "HEAD", "-U3", "--", rel)
	out, err := cmd.Output()
	if err != nil || len(bytes.TrimSpace(out)) == 0 {
		return nil, false
	}
	return parseUnified(out), true
}

func parseUnified(diff []byte) []DiffLine {
	var lines []DiffLine
	for _, line := range strings.Split(string(diff), "\n") {
		if line == "" || strings.HasPrefix(line, "diff ") || strings.HasPrefix(line, "index ") || strings.HasPrefix(line, "@@") || strings.HasPrefix(line, "---") || strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "\\") {
			continue
		}
		switch line[0] {
		case '+':
			lines = append(lines, DiffLine{Kind: "add", Text: line[1:]})
		case '-':
			lines = append(lines, DiffLine{Kind: "del", Text: line[1:]})
		case ' ':
			lines = append(lines, DiffLine{Kind: "ctx", Text: line[1:]})
		}
	}
	return lines
}
