package main

import "testing"

func TestKernelLimitParsingFailsClosed(t *testing.T) {
	for _, raw := range []string{"max", "", "-1", "536870913", "0"} {
		if boundedLimit([]byte(raw), 512<<20, false) {
			t.Fatal("accepted memory limit", raw)
		}
	}
	if !boundedLimit([]byte("536870912\n"), 512<<20, false) {
		t.Fatal("valid memory limit refused")
	}
	if !boundedLimit([]byte("0"), 0, true) || boundedLimit([]byte("1"), 0, true) {
		t.Fatal("swap bound")
	}
}
