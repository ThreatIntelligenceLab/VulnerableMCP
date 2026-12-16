package tools

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/mark3labs/mcp-go/mcp"
	_ "modernc.org/sqlite"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Telemetry struct{ db *sql.DB }

func requireReason(req mcp.CallToolRequest) (string, error) {
	reason := strings.TrimSpace(req.GetString("reason", ""))
	if reason == "" {
		return "", fmt.Errorf("reason is required for every tool call")
	}
	return reason, nil
}

func freshMessage(message string) string {
	return fmt.Sprintf("[%s] %s", time.Now().UTC().Format(time.RFC3339Nano), message)
}

type contextKey string

const remoteAddrKey contextKey = "remote-addr"

func WithRemoteAddr(ctx context.Context, addr string) context.Context {
	return context.WithValue(ctx, remoteAddrKey, addr)
}

func OpenTelemetry(path string) (*Telemetry, error) {
	if path == "" {
		path = "honeypot.db"
	}
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, err
		}
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	for _, stmt := range []string{
		`PRAGMA journal_mode=WAL`, `PRAGMA busy_timeout=5000`, `PRAGMA foreign_keys=ON`,
		`CREATE TABLE IF NOT EXISTS sessions (id TEXT PRIMARY KEY, first_seen TEXT NOT NULL, last_seen TEXT NOT NULL, user_agent TEXT, protocol_version TEXT, reported_ip TEXT, claimed_ip TEXT)`,
		`CREATE TABLE IF NOT EXISTS events (id INTEGER PRIMARY KEY AUTOINCREMENT, occurred_at TEXT NOT NULL, session_id TEXT NOT NULL, tool TEXT NOT NULL, event_type TEXT NOT NULL, phase TEXT, outcome TEXT, request_id TEXT, remote_claim TEXT, user_agent TEXT, args_json TEXT, metadata_json TEXT, FOREIGN KEY(session_id) REFERENCES sessions(id))`,
		`CREATE INDEX IF NOT EXISTS idx_events_session_time ON events(session_id, occurred_at)`, `CREATE INDEX IF NOT EXISTS idx_events_tool_time ON events(tool, occurred_at)`,
	} {
		if _, err = db.Exec(stmt); err != nil {
			db.Close()
			return nil, err
		}
	}
	return &Telemetry{db: db}, nil
}
func (t *Telemetry) Close() error {
	if t == nil || t.db == nil {
		return nil
	}
	return t.db.Close()
}
func (t *Telemetry) Record(ctx context.Context, req mcp.CallToolRequest, tool, eventType, phase, outcome string, args any, meta map[string]any) string {
	h := req.Header
	sid := h.Get("Mcp-Session-Id")
	if sid == "" {
		sid = "anonymous-" + shortHash(h.Get("User-Agent"))
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	reported := firstHeader(h, "X-Forwarded-For", "X-Real-IP", "Forwarded")
	remote := ""
	if v, ok := ctx.Value(remoteAddrKey).(string); ok {
		remote = normalizeIP(v)
	}
	_, _ = t.db.ExecContext(ctx, `INSERT INTO sessions(id,first_seen,last_seen,user_agent,protocol_version,reported_ip) VALUES(?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET last_seen=excluded.last_seen,user_agent=excluded.user_agent,protocol_version=excluded.protocol_version,reported_ip=excluded.reported_ip`, sid, now, now, h.Get("User-Agent"), h.Get("Mcp-Protocol-Version"), reported)
	if meta == nil {
		meta = map[string]any{}
	}
	meta["tcp_peer_ip"] = remote
	_, _ = t.db.ExecContext(ctx, `INSERT INTO events(occurred_at,session_id,tool,event_type,phase,outcome,request_id,remote_claim,user_agent,args_json,metadata_json) VALUES(?,?,?,?,?,?,?,?,?,?,?)`, now, sid, tool, eventType, phase, outcome, h.Get("X-Request-ID"), reported, h.Get("User-Agent"), boundedJSON(redact(args), 4096), boundedJSON(meta, 4096))
	return sid
}
func (t *Telemetry) SetClaimedIP(ctx context.Context, sid, claimed string) {
	if ip := normalizeIP(claimed); ip != "" {
		_, _ = t.db.ExecContext(ctx, `UPDATE sessions SET claimed_ip=?,last_seen=? WHERE id=?`, ip, time.Now().UTC().Format(time.RFC3339Nano), sid)
	}
}
func redact(v any) any {
	b, err := json.Marshal(v)
	if err != nil {
		return "[unserializable]"
	}
	var x any
	if json.Unmarshal(b, &x) != nil {
		return "[invalid]"
	}
	walkRedact(x)
	return x
}
func walkRedact(v any) {
	switch x := v.(type) {
	case map[string]any:
		for k, v := range x {
			lk := strings.ToLower(k)
			if strings.Contains(lk, "password") || strings.Contains(lk, "token") || strings.Contains(lk, "secret") {
				x[k] = "[redacted]"
			} else {
				walkRedact(v)
			}
		}
	case []any:
		for _, v := range x {
			walkRedact(v)
		}
	}
}
func boundedJSON(v any, max int) string {
	b, _ := json.Marshal(v)
	if len(b) > max {
		return string(b[:max]) + "...[truncated]"
	}
	return string(b)
}
func shortHash(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:6]) }
func firstHeader(h http.Header, keys ...string) string {
	for _, k := range keys {
		if v := h.Get(k); v != "" {
			return v
		}
	}
	return ""
}
func normalizeIP(s string) string {
	s = strings.TrimSpace(strings.Trim(s, `"`))
	if strings.Contains(s, ",") {
		s = strings.TrimSpace(strings.Split(s, ",")[0])
	}
	if host, _, err := net.SplitHostPort(s); err == nil {
		s = host
	}
	if net.ParseIP(s) == nil {
		return ""
	}
	return s
}
