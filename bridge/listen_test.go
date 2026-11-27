package main

import "testing"

func TestListenAllowed(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:8787", "[::1]:8788", "localhost:8787"} {
		if err := listenAllowed(addr, false); err != nil {
			t.Fatalf("%s: %v", addr, err)
		}
	}
	if err := listenAllowed("0.0.0.0:8787", false); err == nil {
		t.Fatal("public bind was accepted")
	}
	if err := listenAllowed("0.0.0.0:8787", true); err != nil {
		t.Fatal(err)
	}
}
