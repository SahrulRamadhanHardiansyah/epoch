package detector

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"epoch/internal/models"
)

// Common local database ports probed on loopback.
var localPorts = []int{3306, 3307, 3308, 3309, 5432, 5433, 5434}

// LocalService is a database reachable on a local port.
type LocalService struct {
	Host    string
	Port    int
	Engine  models.Engine
	Version string
	Source  string
	Notes   string
}

// DetectLocalServices scans loopback ports in parallel and identifies engines by
// their wire protocol (not just the port number).
func DetectLocalServices(ctx context.Context) []LocalService {
	type result struct {
		svc LocalService
		ok  bool
	}
	results := make(chan result, len(localPorts))
	var wg sync.WaitGroup
	for _, port := range localPorts {
		wg.Add(1)
		go func(p int) {
			defer wg.Done()
			svc, ok := probePort(ctx, "127.0.0.1", p)
			results <- result{svc: svc, ok: ok}
		}(port)
	}
	wg.Wait()
	close(results)
	out := make([]LocalService, 0, len(localPorts))
	for r := range results {
		if r.ok {
			out = append(out, r.svc)
		}
	}
	// Deterministic ordering by port.
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j].Port < out[i].Port {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

func probePort(ctx context.Context, host string, port int) (LocalService, bool) {
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	dialCtx, cancel := context.WithTimeout(ctx, 900*time.Millisecond)
	defer cancel()
	var dialer net.Dialer
	conn, err := dialer.DialContext(dialCtx, "tcp", addr)
	if err != nil {
		return LocalService{}, false
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(1500 * time.Millisecond))

	if version, ok := readMySQLHandshake(conn); ok {
		return LocalService{Host: host, Port: port, Engine: models.EngineMySQL, Version: version, Source: "port"}, true
	}

	// MySQL writes first; a read timeout here is expected when the server is
	// PostgreSQL, so probe explicitly.
	second, err := net.DialTimeout("tcp", addr, 900*time.Millisecond)
	if err != nil {
		return LocalService{}, false
	}
	defer second.Close()
	_ = second.SetDeadline(time.Now().Add(1500 * time.Millisecond))
	if version, ok := probePostgres(second); ok {
		return LocalService{Host: host, Port: port, Engine: models.EnginePostgres, Version: version, Source: "port"}, true
	}

	// Open port but unknown protocol: only claim it if it is a database port.
	switch port {
	case 3306, 3307, 3308, 3309:
		return LocalService{Host: host, Port: port, Engine: models.EngineMySQL, Source: "port",
			Notes: "Port is open but the server did not complete a MySQL handshake"}, true
	case 5432, 5433, 5434:
		return LocalService{Host: host, Port: port, Engine: models.EnginePostgres, Source: "port",
			Notes: "Port is open but the server did not respond like PostgreSQL"}, true
	}
	return LocalService{}, false
}

// readMySQLHandshake reads the initial handshake packet:
// [3-byte length][1-byte seq][1-byte protocol][NUL-terminated version].
func readMySQLHandshake(conn net.Conn) (string, bool) {
	header := make([]byte, 4)
	if _, err := io.ReadFull(conn, header); err != nil {
		return "", false
	}
	length := int(header[0]) | int(header[1])<<8 | int(header[2])<<16
	if length < 5 || length > 8192 {
		return "", false
	}
	body := make([]byte, length)
	if _, err := io.ReadFull(conn, body); err != nil {
		return "", false
	}
	if body[0] != 0x0a { // protocol version 10
		return "", false
	}
	end := 0
	for end < len(body) && body[end] != 0 {
		end++
	}
	version := string(body[1:end])
	if !looksLikeMySQLVersion(version) {
		return "", false
	}
	return version, true
}

func looksLikeMySQLVersion(v string) bool {
	if v == "" || len(v) > 64 {
		return false
	}
	digits := 0
	for _, r := range v {
		if r >= '0' && r <= '9' {
			digits++
		}
	}
	return digits >= 2 && (strings.Contains(strings.ToLower(v), "mysql") ||
		strings.Contains(strings.ToLower(v), "mariadb") || strings.ContainsAny(v, "."))
}

// probePostgres sends a StartupMessage and inspects the first response byte.
func probePostgres(conn net.Conn) (string, bool) {
	params := []byte("user\x00postgres\x00database\x00postgres\x00\x00")
	length := 8 + len(params)
	msg := make([]byte, length)
	binary.BigEndian.PutUint32(msg[0:4], uint32(length))
	binary.BigEndian.PutUint16(msg[4:6], 3) // protocol 3.0
	binary.BigEndian.PutUint16(msg[6:8], 0)
	copy(msg[8:], params)
	if _, err := conn.Write(msg); err != nil {
		return "", false
	}
	header := make([]byte, 5)
	if _, err := io.ReadFull(conn, header); err != nil {
		return "", false
	}
	kind := header[0]
	size := int(binary.BigEndian.Uint32(header[1:5]))
	if size < 4 || size > 16384 {
		return "", false
	}
	body := make([]byte, size-4)
	if _, err := io.ReadFull(conn, body); err != nil {
		return "", false
	}
	switch kind {
	case 'R':
		// Auth request: password auth required → definitely PostgreSQL.
		if len(body) >= 4 {
			method := binary.BigEndian.Uint32(body[:4])
			if method == 5 || method == 10 || method == 3 {
				return "", true
			}
		}
		return "", true
	case 'E':
		text := parsePGErrorFields(body)
		lower := strings.ToLower(text)
		if strings.Contains(lower, "password") || strings.Contains(lower, "role") ||
			strings.Contains(lower, "database") || strings.Contains(lower, "authentication") {
			return "", true
		}
	}
	return "", false
}

// parsePGErrorFields extracts the human-readable message from ErrorResponse.
func parsePGErrorFields(body []byte) string {
	var parts []string
	for i := 0; i < len(body); {
		code := body[i]
		if code == 0 {
			break
		}
		i++
		end := i
		for end < len(body) && body[end] != 0 {
			end++
		}
		if code == 'M' && end > i {
			parts = append(parts, string(body[i:end]))
		}
		i = end + 1
	}
	return strings.Join(parts, " ")
}

// StackInfo describes an installed all-in-one stack on this machine.
type StackInfo struct {
	Name    string `json:"name"`
	Root    string `json:"root"`
	MySQL   string `json:"mysql"`
	DataDir string `json:"dataDir"`
}

// DetectStacks finds XAMPP/Laragon installs and their MySQL data dirs.
func DetectStacks() []StackInfo {
	var out []StackInfo
	addIfDir := func(name, root string) {
		if info, err := os.Stat(root); err == nil && info.IsDir() {
			mysql := filepath.Join(root, "mysql", "bin", "mysqld.exe")
			out = append(out, StackInfo{Name: name, Root: root, MySQL: mysql})
		}
	}
	addIfDir("XAMPP", `C:\xampp`)
	addIfDir("Laragon", `C:\laragon`)
	if home, err := os.UserHomeDir(); err == nil {
		addIfDir("XAMPP", filepath.Join(home, "xampp"))
	}
	return out
}

// LocalToolVersions probes the versions of discovered binaries.
func LocalToolVersions(ctx context.Context) map[string]string {
	out := map[string]string{}
	probe := func(name string, args ...string) {
		cctx, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
		res, err := runTool(cctx, name, args...)
		if err != nil {
			return
		}
		line := strings.Split(strings.TrimSpace(res), "\n")[0]
		out[name] = compactVersion(line)
	}
	probe("mysql", "--version")
	probe("mysqldump", "--version")
	probe("pg_dump", "--version")
	probe("psql", "--version")
	probe("sqlite3", "--version")
	return out
}

func (s LocalService) String() string {
	return fmt.Sprintf("%s:%d (%s)", s.Host, s.Port, s.Engine)
}
