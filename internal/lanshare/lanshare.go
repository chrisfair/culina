package lanshare

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"culina/internal/models"
)

var ignoredIfacePrefixes = []string{
	"lo",
	"docker",
	"veth",
	"virbr",
	"cni",
	"flannel",
	"podman",
	"lxc",
	"kube",
}

// Manager starts and stops an optional local-network HTTP listener.
type Manager struct {
	mu      sync.Mutex
	handler http.Handler
	ln      net.Listener
	srv     *http.Server
	port    int
	running bool
}

// New returns a LAN sharing Manager wrapping handler.
func New(handler http.Handler) *Manager {
	return &Manager{handler: handler}
}

// Start binds 0.0.0.0:<port> (port 0 chooses an ephemeral port) and serves requests.
func (m *Manager) Start(port int) (models.LANStatus, error) {
	if port != 0 && (port < 1024 || port > 65535) {
		return models.LANStatus{}, fmt.Errorf("port must be between 1024 and 65535 (got %d)", port)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.running && port != 0 && m.port == port {
		return m.statusLocked(), nil
	}
	if m.running {
		_ = m.stopLocked()
	}

	ln, err := net.Listen("tcp4", fmt.Sprintf("0.0.0.0:%d", port))
	if err != nil {
		return models.LANStatus{}, fmt.Errorf("failed to bind LAN port %d: %w", port, err)
	}
	boundPort := ln.Addr().(*net.TCPAddr).Port
	srv := &http.Server{
		Handler:           m.handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	m.ln = ln
	m.srv = srv
	m.port = boundPort
	m.running = true

	go func() {
		_ = srv.Serve(ln)
	}()

	return m.statusLocked(), nil
}

// Stop shuts down the LAN listener if running.
func (m *Manager) Stop() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.stopLocked()
}

func (m *Manager) stopLocked() error {
	if !m.running {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := m.srv.Shutdown(ctx)
	m.ln = nil
	m.srv = nil
	m.running = false
	m.port = 0
	return err
}

// Status reports whether LAN sharing is active and lists reachable URLs.
func (m *Manager) Status() models.LANStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.statusLocked()
}

func (m *Manager) statusLocked() models.LANStatus {
	if !m.running {
		return models.LANStatus{
			Running: false,
			Port:    0,
			URLs:    []string{},
		}
	}
	ips := DetectLANIPs()
	if len(ips) == 0 {
		ips = []string{"127.0.0.1"}
	}
	urls := make([]string, 0, len(ips))
	for _, ip := range ips {
		urls = append(urls, fmt.Sprintf("http://%s:%d", ip, m.port))
	}
	return models.LANStatus{
		Running: true,
		Port:    m.port,
		URLs:    urls,
	}
}

type ifaceIP struct {
	name string
	ip   string
}

func isIgnoredIface(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	for _, prefix := range ignoredIfacePrefixes {
		if lower == prefix || strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func ipPriority(ip string) int {
	if strings.HasPrefix(ip, "192.168.") {
		return 0
	}
	if strings.HasPrefix(ip, "10.") {
		return 1
	}
	if strings.HasPrefix(ip, "172.") {
		return 2
	}
	return 3
}

func filterAndSortIPs(entries []ifaceIP) []string {
	seen := map[string]bool{}
	var out []string
	for _, e := range entries {
		if isIgnoredIface(e.name) {
			continue
		}
		parsed := net.ParseIP(strings.TrimSpace(e.ip))
		if parsed == nil || parsed.IsLoopback() || parsed.To4() == nil {
			continue
		}
		s := parsed.To4().String()
		if seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool {
		pi, pj := ipPriority(out[i]), ipPriority(out[j])
		if pi != pj {
			return pi < pj
		}
		return out[i] < out[j]
	})
	return out
}

// DetectLANIPs enumerates active non-virtual IPv4 addresses on this machine.
func DetectLANIPs() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var entries []ifaceIP
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.IsLoopback() || ip.To4() == nil {
				continue
			}
			entries = append(entries, ifaceIP{name: iface.Name, ip: ip.To4().String()})
		}
	}
	return filterAndSortIPs(entries)
}
