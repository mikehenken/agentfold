package main

import (
	"strings"
	"testing"
	"time"
)

func TestEventsFromCliBlob(t *testing.T) {
	raw := []byte(`{"role":"assistant","content":[{"type":"reasoning","text":"Looking"},{"type":"tool-call","toolCallId":"c1","toolName":"Shell","args":{"command":"ls"}}]}`)
	evs := eventsFromCliBlob(raw, time.Unix(0, 0))
	if len(evs) != 2 || evs[0].Kind != "agent_thought_chunk" || evs[0].Text != "Looking" {
		t.Fatalf("thought %#v", evs)
	}
	if evs[1].Kind != "execute" || evs[1].Command != "ls" {
		t.Fatalf("tool %#v", evs[1])
	}
	user := []byte(`{"role":"user","content":[{"type":"text","text":"before <user_query>\nls\n</user_query>"}]}`)
	got := eventsFromCliBlob(user, time.Unix(0, 0))
	if len(got) != 1 || got[0].Type != "user" || strings.TrimSpace(got[0].Text) != "ls" {
		t.Fatalf("user %#v", got)
	}
}
