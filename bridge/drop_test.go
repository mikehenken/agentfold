package main

import "testing"

func TestRetriableText(t *testing.T) {
	if !retriableText("Error: RetriableError: [unavailable] PING timed out") {
		t.Fatal("ping")
	}
	if !retriableText("getaddrinfo EAI_AGAIN agentn.global.api5.cursor.sh") {
		t.Fatal("dns")
	}
	if retriableText("Edited MainActivity.kt and the tests passed") {
		t.Fatal("normal text")
	}
}
