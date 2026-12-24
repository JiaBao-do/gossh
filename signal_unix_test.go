//go:build linux

package main

import (
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

// ssh must start with SIGINT not ignored, or Ctrl+C can't stop a port forward.
func TestChildCanBeInterrupted(t *testing.T) {
	stop := catchInterrupt()
	defer stop()
	out, err := exec.Command("grep", "SigIgn", "/proc/self/status").Output()
	if err != nil {
		t.Fatal(err)
	}
	mask, err := strconv.ParseUint(strings.TrimSpace(strings.TrimPrefix(string(out), "SigIgn:")), 16, 64)
	if err != nil {
		t.Fatal(err)
	}
	if mask&(1<<1) != 0 { // bit 1 is SIGINT (signal 2)
		t.Fatal("child process starts with SIGINT ignored")
	}
}
