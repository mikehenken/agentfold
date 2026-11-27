package main

import "strings"

func retriableText(s string) bool {
	low := strings.ToLower(s)
	for _, needle := range []string{
		"eai_again",
		"ping timed out",
		"retriableerror",
		"getaddrinfo",
		"connection reset",
		"connection refused",
		"broken pipe",
		"i/o timeout",
		"temporarily unavailable",
		"network is unreachable",
		"no such host",
		"tls handshake timeout",
		"unexpected eof",
		"eof",
	} {
		if strings.Contains(low, needle) {
			return true
		}
	}
	return false
}
