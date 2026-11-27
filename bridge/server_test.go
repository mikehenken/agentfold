package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLoopbackHealthWithoutToken(t *testing.T) {
	srv := NewServer(NewSessionStore(), "secret", true)
	req := httptest.NewRequest(http.MethodGet, "/v1/health", nil)
	req.RemoteAddr = "127.0.0.1:4242"
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", rr.Code, rr.Body.String())
	}
	var health map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &health); err != nil {
		t.Fatal(err)
	}
	if health["agentLoggedIn"] != false || health["agentLoginKnown"] != true || health["mock"] != true {
		t.Fatalf("health=%v", health)
	}
}

func TestHealthUnauthorized(t *testing.T) {
	srv := NewServer(NewSessionStore(), "secret", true)
	req := httptest.NewRequest(http.MethodGet, "/v1/health", nil)
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("code=%d", rr.Code)
	}
}

func TestCreateSessionAndPromptMock(t *testing.T) {
	srv := NewServer(NewSessionStore(), "secret", true)
	body, _ := json.Marshal(map[string]string{"cwd": "/tmp", "mode": "ask"})
	req := httptest.NewRequest(http.MethodPost, "/v1/sessions", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer secret")
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != 200 {
		t.Fatalf("create code=%d body=%s", rr.Code, rr.Body.String())
	}
	var sess Session
	if err := json.Unmarshal(rr.Body.Bytes(), &sess); err != nil {
		t.Fatal(err)
	}

	pbody, _ := json.Marshal(map[string]string{"text": "Reply with exactly: OK-AF"})
	req2 := httptest.NewRequest(http.MethodPost, "/v1/sessions/"+sess.ID+"/prompt", bytes.NewReader(pbody))
	req2.Header.Set("Authorization", "Bearer secret")
	rr2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr2, req2)
	if rr2.Code != 200 {
		t.Fatalf("prompt code=%d", rr2.Code)
	}
}

func TestSessionListOmitsTranscript(t *testing.T) {
	store := NewSessionStore()
	sess := store.Create("local", "/tmp", "agent")
	store.Append(sess.ID, TranscriptEvent{Type: "user", Text: "hello"})
	srv := NewServer(store, "secret", true)
	req := httptest.NewRequest(http.MethodGet, "/v1/sessions", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	var list []Session
	if err := json.Unmarshal(rr.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Title != "hello" || len(list[0].Events) != 0 {
		t.Fatalf("list=%#v", list)
	}
}

func TestArchiveSession(t *testing.T) {
	store := NewSessionStore()
	sess := store.Create("local", "/tmp", "agent")
	store.SetStatus(sess.ID, "running")
	srv := NewServer(store, "secret", true)
	req := httptest.NewRequest(http.MethodPost, "/v1/sessions/"+sess.ID+"/archive", bytes.NewReader([]byte(`{"archived":true}`)))
	req.Header.Set("Authorization", "Bearer secret")
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != 200 {
		t.Fatalf("archive code=%d body=%s", rr.Code, rr.Body.String())
	}
	got := store.Get(sess.ID)
	if got == nil || !got.Archived || got.Status == "running" {
		t.Fatalf("stored %#v", got)
	}
	req = httptest.NewRequest(http.MethodPost, "/v1/sessions/"+sess.ID+"/archive", bytes.NewReader([]byte(`{"archived":false}`)))
	req.Header.Set("Authorization", "Bearer secret")
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != 200 || store.Get(sess.ID).Archived {
		t.Fatalf("unarchive code=%d archived=%v", rr.Code, store.Get(sess.ID).Archived)
	}
}

func TestDeleteSessionRoute(t *testing.T) {
	store := NewSessionStore()
	keep := store.Create("local", "/tmp", "agent")
	gone := store.Create("local", "/tmp", "agent")
	srv := NewServer(store, "secret", true)
	req := httptest.NewRequest(http.MethodPost, "/v1/sessions/"+gone.ID+"/delete", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != 200 {
		t.Fatalf("delete code=%d body=%s", rr.Code, rr.Body.String())
	}
	if store.Get(gone.ID) != nil || store.Get(keep.ID) == nil {
		t.Fatal("route deleted the wrong chat")
	}
	req = httptest.NewRequest(http.MethodPost, "/v1/sessions/"+gone.ID+"/delete", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("second delete code=%d", rr.Code)
	}
}

func TestRefuseBrowserOrigin(t *testing.T) {
	srv := NewServer(NewSessionStore(), "secret", true)
	req := httptest.NewRequest(http.MethodGet, "/v1/health", nil)
	req.Header.Set("Authorization", "Bearer secret")
	req.Header.Set("Origin", "https://evil.example")
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("code=%d", rr.Code)
	}
}
