package main

import "testing"

func TestLoginTextMeansSignedIn(t *testing.T) {
	if loginTextMeansSignedIn("not logged in", nil) {
		t.Fatal("unsigned text counted as signed in")
	}
	if loginTextMeansSignedIn("", nil) {
		t.Fatal("empty text counted as signed in")
	}
	if !loginTextMeansSignedIn("Logged in", nil) {
		t.Fatal("logged-in text was rejected")
	}
}
