package main

import "strings"

// DiffLine is one row of a file change. Kind is add, del, ctx, or more.
type DiffLine struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// FileEdit is a collapsible change card: a new file or an edit.
type FileEdit struct {
	ToolID  string     `json:"toolId,omitempty"`
	Path    string     `json:"path"`
	Status  string     `json:"status"` // added, modified, deleted
	Added   int        `json:"added"`
	Removed int        `json:"removed"`
	Lines   []DiffLine `json:"lines,omitempty"`
}

// BuildFileEdit turns an ACP diff (old/new text) into a short line diff.
func BuildFileEdit(toolID, path, oldText, newText string) FileEdit {
	oldLines := splitLines(oldText)
	newLines := splitLines(newText)
	status := "modified"
	switch {
	case strings.TrimSpace(oldText) == "" && strings.TrimSpace(newText) != "":
		status = "added"
	case strings.TrimSpace(newText) == "" && strings.TrimSpace(oldText) != "":
		status = "deleted"
	}
	var lines []DiffLine
	var added, removed int
	if status == "added" {
		for _, line := range newLines {
			lines = append(lines, DiffLine{Kind: "add", Text: line})
		}
		added = len(newLines)
	} else if status == "deleted" {
		for _, line := range oldLines {
			lines = append(lines, DiffLine{Kind: "del", Text: line})
		}
		removed = len(oldLines)
	} else {
		lines, added, removed = lineDiff(oldLines, newLines)
	}
	if len(lines) > 80 {
		extra := len(lines) - 80
		lines = append(lines[:80], DiffLine{Kind: "more", Text: itoa(extra) + " more lines"})
	}
	return FileEdit{
		ToolID:  toolID,
		Path:    path,
		Status:  status,
		Added:   added,
		Removed: removed,
		Lines:   lines,
	}
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	parts := strings.Split(s, "\n")
	if len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	return parts
}

// lineDiffHook, when set, replaces the line diff. Tests use it to prove a
// chat open does not rebuild a large diff. Production leaves it nil.
var lineDiffHook func(a, b []string) ([]DiffLine, int, int)

func lineDiff(a, b []string) (lines []DiffLine, added, removed int) {
	if lineDiffHook != nil {
		return lineDiffHook(a, b)
	}
	prefix := 0
	for prefix < len(a) && prefix < len(b) && a[prefix] == b[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(a)-prefix && suffix < len(b)-prefix && a[len(a)-1-suffix] == b[len(b)-1-suffix] {
		suffix++
	}
	midA := a[prefix : len(a)-suffix]
	midB := b[prefix : len(b)-suffix]
	var mid []DiffLine
	if int64(len(midA))*int64(len(midB)) > 200000 {
		// The shared edges are already removed. What remains really was replaced.
		for _, line := range midA {
			mid = append(mid, DiffLine{Kind: "del", Text: line})
		}
		for _, line := range midB {
			mid = append(mid, DiffLine{Kind: "add", Text: line})
		}
		added, removed = len(midB), len(midA)
	} else {
		mid, added, removed = lcsDiff(midA, midB)
	}
	ctxBefore := prefix
	if ctxBefore > 3 {
		ctxBefore = 3
	}
	ctxAfter := suffix
	if ctxAfter > 3 {
		ctxAfter = 3
	}
	for i := prefix - ctxBefore; i < prefix; i++ {
		lines = append(lines, DiffLine{Kind: "ctx", Text: a[i]})
	}
	lines = append(lines, mid...)
	for i := 0; i < ctxAfter; i++ {
		lines = append(lines, DiffLine{Kind: "ctx", Text: a[len(a)-suffix+i]})
	}
	return lines, added, removed
}

func lcsDiff(a, b []string) (lines []DiffLine, added, removed int) {
	n, m := len(a), len(b)
	if n == 0 && m == 0 {
		return nil, 0, 0
	}
	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}
	i, j := 0, 0
	for i < n && j < m {
		if a[i] == b[j] {
			lines = append(lines, DiffLine{Kind: "ctx", Text: a[i]})
			i++
			j++
			continue
		}
		if dp[i+1][j] >= dp[i][j+1] {
			lines = append(lines, DiffLine{Kind: "del", Text: a[i]})
			removed++
			i++
			continue
		}
		lines = append(lines, DiffLine{Kind: "add", Text: b[j]})
		added++
		j++
	}
	for ; i < n; i++ {
		lines = append(lines, DiffLine{Kind: "del", Text: a[i]})
		removed++
	}
	for ; j < m; j++ {
		lines = append(lines, DiffLine{Kind: "add", Text: b[j]})
		added++
	}
	return lines, added, removed
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [16]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
