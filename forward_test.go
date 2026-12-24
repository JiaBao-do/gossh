package main

import (
	"net"
	"strconv"
	"strings"
	"testing"
)

func TestParseForwardSpec(t *testing.T) {
	cases := []struct {
		spec, flag, value string
		wantErr           bool
	}{
		{"8080", "-L", "8080:localhost:8080", false},
		{"8080:80", "-L", "8080:localhost:80", false},
		{"1:80", "-L", "1:localhost:80", false},
		{"5433:db.internal:5432", "-L", "5433:db.internal:5432", false},
		{"0.0.0.0:8080:web:80", "-L", "0.0.0.0:8080:web:80", false},
		{"L:8080:80", "-L", "8080:localhost:80", false},
		{"R:9000:3000", "-R", "9000:localhost:3000", false},
		{"r:9000:web:3000", "-R", "9000:web:3000", false},
		{"D:1080", "-D", "1080", false},
		{"d:127.0.0.1:1080", "-D", "127.0.0.1:1080", false},
		{"abc", "", "", true},
		{"70000", "", "", true},
		{"8080::80", "", "", true},
		{"X:80", "", "", true},
		{"1:2:3:4:5", "", "", true},
	}
	for _, c := range cases {
		f, err := parseForwardSpec(c.spec, "prod")
		if c.wantErr {
			if err == nil {
				t.Errorf("%q: expected error, got %+v", c.spec, f)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: %v", c.spec, err)
			continue
		}
		if f.flag != c.flag || f.value != c.value {
			t.Errorf("%q: got %s %s, want %s %s", c.spec, f.flag, f.value, c.flag, c.value)
		}
	}
}

func TestLastForward(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AppData", dir)         // os.UserConfigDir on Windows
	t.Setenv("XDG_CONFIG_HOME", dir) // and on Linux
	t.Setenv("HOME", dir)            // and on macOS

	var s hostState
	s.rememberForward("prod", "5433:db.internal:5432")
	s.rememberForward("prod", "D:1081")
	s.rememberForward("prod", "R:9000:localhost:3000")
	if err := saveState(s); err != nil {
		t.Fatal(err)
	}

	cases := []struct{ flag, port, target string }{
		{"-L", "5433", "db.internal:5432"},
		{"-R", "9000", "localhost:3000"},
		{"-D", "1081", ""},
	}
	for _, c := range cases {
		port, target, ok := lastForward("prod", c.flag)
		if !ok || port != c.port || target != c.target {
			t.Errorf("%s: got %q %q %v", c.flag, port, target, ok)
		}
	}
	if _, _, ok := lastForward("other", "-L"); ok {
		t.Error("other host should have nothing saved")
	}
}

func TestCheckLocalPort(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	if err := checkLocalPort(port); err == nil || !strings.Contains(err.Error(), port) {
		t.Fatalf("busy port: got %v", err)
	}
	l.Close()
	if err := checkLocalPort(port); err != nil {
		t.Fatalf("freed port: %v", err)
	}
}

// A leftover forward holding only [::1]:port must still be reported.
func TestCheckLocalPortIPv6(t *testing.T) {
	l, err := net.Listen("tcp", "[::1]:0")
	if err != nil {
		t.Skip("no IPv6 loopback")
	}
	defer l.Close()
	port := strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	if err := checkLocalPort(port); err == nil {
		t.Fatal("port busy on ::1 was reported free")
	}
}
