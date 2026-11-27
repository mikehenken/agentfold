package main

import (
	"crypto/rand"
	"encoding/hex"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8787", "listen address")
	tokenPath := flag.String("token", "", "token file (default ~/.config/agentfold/token)")
	mock := flag.Bool("mock", false, "mock agent replies (or AGENTFOLD_MOCK=1)")
	allowRemote := flag.Bool("allow-remote", false, "listen on a non-loopback address")
	flag.Parse()

	if os.Getenv("AGENTFOLD_MOCK") == "1" {
		*mock = true
	}

	path := *tokenPath
	if path == "" {
		home, _ := os.UserHomeDir()
		path = filepath.Join(home, ".config", "agentfold", "token")
	}
	token, err := ensureToken(path)
	if err != nil {
		log.Fatal(err)
	}

	home, _ := os.UserHomeDir()
	store, err := OpenSessionStore(filepath.Join(home, ".config", "agentfold", "sessions"))
	if err != nil {
		log.Fatal(err)
	}
	acpDir := filepath.Join(home, ".cursor", "acp-sessions")
	if n, err := ImportCursorChats(store, filepath.Join(home, ".cursor", "chats"), acpDir); err != nil {
		log.Printf("import cursor chats: %v", err)
	} else if n > 0 {
		log.Printf("imported %d device chats", n)
	}
	if n, err := ImportAcpSessions(store, acpDir); err != nil {
		log.Printf("import device sessions: %v", err)
	} else if n > 0 {
		log.Printf("imported %d device sessions", n)
	}
	srv := NewServer(store, token, *mock)
	go watchCursorCLI(store, srv, filepath.Join(home, ".cursor", "chats"))

	if err := listenAllowed(*addr, *allowRemote); err != nil {
		log.Fatal(err)
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Fprintf(os.Stderr, "agentfoldd listening on http://%s mock=%v token=%s\n", *addr, *mock, path)
	log.Fatal(http.Serve(ln, srv.Handler()))
}

func ensureToken(path string) (string, error) {
	if b, err := os.ReadFile(path); err == nil {
		return string(bytesTrim(b)), nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	tok := hex.EncodeToString(raw[:])
	if err := os.WriteFile(path, []byte(tok+"\n"), 0o600); err != nil {
		return "", err
	}
	return tok, nil
}

// listenAllowed keeps a default install on localhost. A public bind can
// read files and start agents for anyone who has the bearer token.
func listenAllowed(addr string, allowRemote bool) error {
	if allowRemote {
		return nil
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("listen address: %w", err)
	}
	if host == "localhost" {
		return nil
	}
	ip := net.ParseIP(host)
	if ip != nil && ip.IsLoopback() {
		return nil
	}
	return fmt.Errorf("refusing %s (pass -allow-remote only on a network you trust)", addr)
}

func bytesTrim(b []byte) []byte {
	for len(b) > 0 && (b[len(b)-1] == '\n' || b[len(b)-1] == '\r' || b[len(b)-1] == ' ') {
		b = b[:len(b)-1]
	}
	return b
}
