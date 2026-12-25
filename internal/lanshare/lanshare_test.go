package lanshare

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestManagerLifecycle(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/ping", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("pong"))
	})

	m := New(mux)
	if st := m.Status(); st.Running || len(st.URLs) != 0 {
		t.Fatalf("expected stopped status, got %+v", st)
	}
	if err := m.Stop(); err != nil {
		t.Fatalf("Stop when stopped: %v", err)
	}
	if _, err := m.Start(80); err == nil {
		t.Fatalf("expected error for privileged port 80")
	}
	if _, err := m.Start(70000); err == nil {
		t.Fatalf("expected error for out-of-range port")
	}

	st, err := m.Start(0)
	if err != nil || !st.Running || st.Port <= 0 || len(st.URLs) == 0 {
		t.Fatalf("Start(0): %+v err=%v", st, err)
	}

	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/ping", st.Port))
	if err != nil {
		t.Fatalf("GET /ping: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	// Idempotent Start on same bound port.
	stSame, err := m.Start(st.Port)
	if err != nil || stSame.Port != st.Port {
		t.Fatalf("idempotent Start failed: %+v err=%v", stSame, err)
	}

	// Re-bind to a new ephemeral port.
	st2, err := m.Start(0)
	if err != nil || !st2.Running {
		t.Fatalf("restart Start(0): %+v err=%v", st2, err)
	}

	if err := m.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if m.Status().Running {
		t.Fatalf("expected Running=false after Stop")
	}
}

func TestFilterAndSortIPs(t *testing.T) {
	entries := []ifaceIP{
		{name: "lo", ip: "127.0.0.1"},
		{name: "docker0", ip: "172.17.0.1"},
		{name: "veth123", ip: "10.99.0.1"},
		{name: "virbr0", ip: "192.168.122.1"},
		{name: "eth0", ip: "203.0.113.5"},
		{name: "wlan0", ip: "172.16.0.10"},
		{name: "enp3s0", ip: "10.0.0.5"},
		{name: "br0", ip: "192.168.1.118"},
		{name: "br0", ip: "192.168.1.118"},
		{name: "enp4s0", ip: "fe80::1"},
		{name: "enp5s0", ip: "not-an-ip"},
	}
	got := filterAndSortIPs(entries)
	want := []string{"192.168.1.118", "10.0.0.5", "172.16.0.10", "203.0.113.5"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestDetectLANIPs(t *testing.T) {
	// Smoke check that DetectLANIPs runs cleanly and never emits loopback/docker interfaces.
	for _, ip := range DetectLANIPs() {
		if strings.HasPrefix(ip, "127.") {
			t.Fatalf("loopback IP leaked: %s", ip)
		}
	}
}
