package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"

	"github.com/creack/pty"
)

const (
	maxShells     = 4
	shellCap      = 200 * 1024
	shellWriteCap = 16 * 1024
)

type shellProc struct {
	id    string
	title string
	ptmx  *os.File
	cmd   *exec.Cmd
	mu    sync.Mutex
	base  int
	buf   []byte
	alive bool
}

type shellHub struct {
	mu   sync.Mutex
	next int
	all  map[string]*shellProc
}

func newShellHub() *shellHub {
	return &shellHub{all: map[string]*shellProc{}}
}

func (h *shellHub) start(cwd string) (*shellProc, error) {
	resolved, err := openAllowed(cwd)
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(resolved)
	if err != nil || !st.IsDir() {
		return nil, fmt.Errorf("not a folder")
	}
	h.mu.Lock()
	open := 0
	for _, sh := range h.all {
		sh.mu.Lock()
		up := sh.alive
		sh.mu.Unlock()
		if up {
			open++
		}
	}
	if open >= maxShells {
		h.mu.Unlock()
		return nil, fmt.Errorf("four terminals are already open")
	}
	h.next++
	title := "Terminal " + strconv.Itoa(h.next)
	h.mu.Unlock()

	cmd := exec.Command("bash", "-i")
	cmd.Dir = resolved
	cmd.Env = append(os.Environ(), "TERM=xterm-256color")
	ptmx, err := pty.Start(cmd)
	if err != nil {
		if strings.Contains(err.Error(), "executable") || strings.Contains(err.Error(), "no such file") {
			return nil, fmt.Errorf("could not start a shell")
		}
		return nil, fmt.Errorf("this host has no terminal device")
	}
	_ = pty.Setsize(ptmx, &pty.Winsize{Cols: 80, Rows: 24})
	sh := &shellProc{id: newID(), title: title, ptmx: ptmx, cmd: cmd, alive: true}
	h.mu.Lock()
	h.all[sh.id] = sh
	h.mu.Unlock()
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := ptmx.Read(buf)
			if n > 0 {
				sh.append(append([]byte(nil), buf[:n]...))
			}
			if err != nil {
				sh.mu.Lock()
				sh.alive = false
				sh.mu.Unlock()
				return
			}
		}
	}()
	return sh, nil
}

func (sh *shellProc) append(chunk []byte) {
	sh.mu.Lock()
	defer sh.mu.Unlock()
	sh.buf = append(sh.buf, chunk...)
	if len(sh.buf) > shellCap {
		drop := len(sh.buf) - shellCap
		sh.buf = append([]byte(nil), sh.buf[drop:]...)
		sh.base += drop
	}
}

func (sh *shellProc) since(off int) (string, int, bool) {
	sh.mu.Lock()
	defer sh.mu.Unlock()
	if off < sh.base {
		off = sh.base
	}
	i := off - sh.base
	if i > len(sh.buf) {
		i = len(sh.buf)
	}
	raw := sh.buf[i:]
	hold := trailingPartialUTF8(raw)
	raw = raw[:len(raw)-hold]
	return string(raw), sh.base + i + len(raw), sh.alive
}

func trailingPartialUTF8(b []byte) int {
	i := len(b) - 1
	if i < 0 || b[i] < 0x80 {
		return 0
	}
	cont := 0
	for i >= 0 && b[i]&0xC0 == 0x80 && cont < 3 {
		cont++
		i--
	}
	if i < 0 {
		return cont
	}
	need := 0
	switch {
	case b[i]&0xE0 == 0xC0:
		need = 2
	case b[i]&0xF0 == 0xE0:
		need = 3
	case b[i]&0xF8 == 0xF0:
		need = 4
	default:
		return 0
	}
	have := cont + 1
	if have < need {
		return have
	}
	return 0
}

func (sh *shellProc) resize(cols, rows int) error {
	if cols < 2 || rows < 2 || cols > 500 || rows > 200 {
		return fmt.Errorf("bad terminal size")
	}
	return pty.Setsize(sh.ptmx, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
}

func (sh *shellProc) write(data string) error {
	if len(data) > shellWriteCap {
		data = data[:shellWriteCap]
	}
	_, err := io.WriteString(sh.ptmx, data)
	return err
}

func (h *shellHub) close(id string) {
	h.mu.Lock()
	sh := h.all[id]
	delete(h.all, id)
	h.mu.Unlock()
	if sh == nil {
		return
	}
	sh.mu.Lock()
	sh.alive = false
	sh.mu.Unlock()
	if sh.cmd != nil && sh.cmd.Process != nil {
		_ = sh.cmd.Process.Kill()
	}
	if sh.ptmx != nil {
		_ = sh.ptmx.Close()
	}
}

func (h *shellHub) get(id string) *shellProc {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.all[id]
}

func (h *shellHub) list() []map[string]any {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]map[string]any, 0, len(h.all))
	for _, sh := range h.all {
		sh.mu.Lock()
		out = append(out, map[string]any{"id": sh.id, "title": sh.title, "alive": sh.alive})
		sh.mu.Unlock()
	}
	return out
}

func (s *Server) shells(w http.ResponseWriter, r *http.Request) {
	if !fromLoopback(r) {
		http.Error(w, "shells stay on this phone", http.StatusForbidden)
		return
	}
	if s.terms == nil {
		s.terms = newShellHub()
	}
	id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/v1/shells"), "/")
	if id == "" {
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, map[string]any{"shells": s.terms.list()})
		case http.MethodPost:
			var body struct {
				Cwd string `json:"cwd"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			sh, err := s.terms.start(body.Cwd)
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			writeJSON(w, map[string]any{"id": sh.id, "title": sh.title, "alive": true, "output": "", "next": 0})
		default:
			http.Error(w, "method", 405)
		}
		return
	}
	sh := s.terms.get(id)
	if sh == nil {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case http.MethodGet:
		off, _ := strconv.Atoi(r.URL.Query().Get("since"))
		out, next, alive := sh.since(off)
		writeJSON(w, map[string]any{"id": sh.id, "title": sh.title, "output": out, "next": next, "alive": alive})
	case http.MethodPost:
		var body struct {
			Data string `json:"data"`
			Cols int    `json:"cols"`
			Rows int    `json:"rows"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if body.Cols > 0 || body.Rows > 0 {
			if err := sh.resize(body.Cols, body.Rows); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
		}
		if body.Data != "" {
			if err := sh.write(body.Data); err != nil {
				http.Error(w, "shell closed", 400)
				return
			}
		}
		writeJSON(w, map[string]string{"ok": "wrote"})
	case http.MethodDelete:
		s.terms.close(id)
		writeJSON(w, map[string]string{"ok": "closed"})
	default:
		http.Error(w, "method", 405)
	}
}
