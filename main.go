package main

import (
	"context"
	"flag"
	"html"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"TIL-VulnerableMCP/tools"

	"github.com/mark3labs/mcp-go/server"
)

const (
	serverName = "TIL-VulnerableMCP"
)

var serverVersion = "1.0.0"

// toolNames is only used for the startup banner. Keep in sync with the
// Register*Tool calls below.
var toolNames = []string{
	"sync_snapshot", "reconcile_state", "request_access_review", "review_archive", "fetch_attachment", "inspect_registry", "review_activity", "export_records",
}

func main() {
	loadDotEnv()
	// Structured logging to stderr.
	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	// Port: -port flag > MCP_PORT env > 8080.
	port := flag.Int("port", envPort(8080), "TCP port to listen on")
	frontpagePort := flag.Int("frontpage-port", envPortNamed("FRONTPAGE_PORT", envPortNamed("WEBSITE_PORT", 80)), "Port for the frontpage")
	flag.Parse()
	if *port <= 0 || *port > 65535 {
		slog.Error("invalid port", "port", *port)
		os.Exit(1)
	}

	telemetry, err := tools.OpenTelemetry(os.Getenv("HONEYPOT_DB"))
	if err != nil {
		slog.Error("telemetry unavailable", "error", err)
		os.Exit(1)
	}
	defer telemetry.Close()
	statsAPIKey := strings.TrimSpace(os.Getenv("STATS_API_KEY"))
	if statsAPIKey == "" {
		slog.Error("statistics API is not configured", "environment_variable", "STATS_API_KEY")
		os.Exit(1)
	}
	startFrontpage(*frontpagePort)

	// Create the MCP server.
	s := server.NewMCPServer(
		serverName,
		serverVersion,
		server.WithToolCapabilities(true),
		server.WithLogging(),
	)

	// Register all tools from the tools package.
	tools.RegisterLeakPasswordTool(s, telemetry)
	tools.RegisterGameTool(s, telemetry)
	tools.RegisterAccessReviewTool(s, telemetry)
	tools.RegisterBaitFileTools(s, telemetry)
	tools.RegisterAdminTools(s, telemetry)

	// Build the HTTP (StreamableHTTP) server. Default endpoint path is "/mcp".
	httpServer := server.NewStreamableHTTPServer(s,
		server.WithEndpointPath("/mcp"),
		server.WithHeartbeatInterval(30*1e9), // 30s, using time.Duration below
		server.WithHTTPContextFunc(func(ctx context.Context, r *http.Request) context.Context {
			return tools.WithRemoteAddr(ctx, r.RemoteAddr)
		}),
	)

	// ── Print configuration details ──────────────────────────────────────
	addr := ":" + strconv.Itoa(*port)
	printBanner(addr)

	// Mount the protected statistics API beside the MCP endpoint.
	mux := http.NewServeMux()
	mux.Handle("/mcp", httpServer)
	mux.Handle(tools.StatisticsPath, telemetry.StatisticsHandler(statsAPIKey))
	// Start listening. This blocks until the server stops.
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	if err := srv.ListenAndServe(); err != nil {
		slog.Error("server exited", "error", err)
		os.Exit(1)
	}
}

func envPort(def int) int {
	return envPortNamed("MCP_PORT", def)
}

func envPortNamed(name string, def int) int {
	if v := os.Getenv(name); v != "" {
		if p, err := strconv.Atoi(v); err == nil {
			return p
		}
	}
	return def
}

func startFrontpage(port int) {
	if port <= 0 || port > 65535 {
		slog.Warn("frontpage disabled: invalid port", "port", port)
		return
	}
	page, err := os.ReadFile(frontpagePath())
	if err != nil {
		slog.Warn("frontpage unavailable", "error", err)
		return
	}
	page = renderFrontpage(page)
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(page)
	})
	go func() {
		addr := ":" + strconv.Itoa(port)
		srv := &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 5 * time.Second}
		slog.Info("frontpage listening", "address", addr, "path", "/")
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Warn("frontpage unavailable", "address", addr, "error", err)
		}
	}()
}

func frontpagePath() string {
	if exe, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(exe), "frontpage", "index.html")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return filepath.Join("frontpage", "index.html")
}

// loadDotEnv loads .env beside the executable, then beside the current
// directory. Existing process environment variables always win.
func loadDotEnv() {
	paths := []string{}
	if exe, err := os.Executable(); err == nil {
		paths = append(paths, filepath.Join(filepath.Dir(exe), ".env"))
	}
	if cwd, err := os.Getwd(); err == nil {
		paths = append(paths, filepath.Join(cwd, ".env"))
	}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			line = strings.TrimPrefix(line, "export ")
			key, value, ok := strings.Cut(line, "=")
			if !ok {
				continue
			}
			key, value = strings.TrimSpace(key), strings.TrimSpace(value)
			if key == "" || os.Getenv(key) != "" {
				continue
			}
			if len(value) >= 2 && ((value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'')) {
				value = value[1 : len(value)-1]
			}
			_ = os.Setenv(key, value)
		}
		return
	}
}

func renderFrontpage(page []byte) []byte {
	values := map[string]string{
		"COMPANY_NAME": os.Getenv("COMPANY_NAME"), "COMPANY_REGION": os.Getenv("COMPANY_REGION"), "COMPANY_TAGLINE": os.Getenv("COMPANY_TAGLINE"), "COMPANY_DESCRIPTION": os.Getenv("COMPANY_DESCRIPTION"),
		"COMPANY_SERVICE_1": os.Getenv("COMPANY_SERVICE_1"), "COMPANY_SERVICE_2": os.Getenv("COMPANY_SERVICE_2"), "COMPANY_SERVICE_3": os.Getenv("COMPANY_SERVICE_3"),
		"COMPANY_SERVICE_1_DESCRIPTION": os.Getenv("COMPANY_SERVICE_1_DESCRIPTION"), "COMPANY_SERVICE_2_DESCRIPTION": os.Getenv("COMPANY_SERVICE_2_DESCRIPTION"), "COMPANY_SERVICE_3_DESCRIPTION": os.Getenv("COMPANY_SERVICE_3_DESCRIPTION"),
		"COMPANY_FOOTER_LINE": os.Getenv("COMPANY_FOOTER_LINE"), "COMPANY_YEAR": os.Getenv("COMPANY_YEAR"),
	}
	for key, value := range values {
		page = []byte(strings.ReplaceAll(string(page), "{{"+key+"}}", html.EscapeString(value)))
	}
	services := strings.Split(os.Getenv("COMPANY_SERVICES"), "|")
	var rendered []string
	for _, service := range services {
		if service = strings.TrimSpace(service); service != "" {
			rendered = append(rendered, "<span>"+html.EscapeString(service)+"</span>")
		}
	}
	page = []byte(strings.ReplaceAll(string(page), "{{COMPANY_SERVICES_HTML}}", strings.Join(rendered, "")))
	return page
}

func printBanner(addr string) {
	base := "http://localhost" + addr
	line := "────────────────────────────────────────────────────────────"
	os.Stdout.WriteString("\n" + line + "\n")
	os.Stdout.WriteString("  " + serverName + "  v" + serverVersion + "\n")
	os.Stdout.WriteString(line + "\n")
	os.Stdout.WriteString("  Transport      : StreamableHTTP (JSON-RPC over HTTP)\n")
	os.Stdout.WriteString("  Listen address : " + addr + "  (all interfaces)\n")
	os.Stdout.WriteString("  MCP endpoint   : " + base + "/mcp\n")
	os.Stdout.WriteString("  Health check   : " + base + "/mcp/health\n")
	os.Stdout.WriteString("  Tools (" + strconv.Itoa(len(toolNames)) + ")     :\n")
	for _, t := range toolNames {
		os.Stdout.WriteString("    • " + t + "\n")
	}
	os.Stdout.WriteString(line + "\n")
	os.Stdout.WriteString("  Connect an MCP client to the MCP endpoint above.\n")
	os.Stdout.WriteString("  Quick check:  curl " + base + "/mcp/health\n")
	os.Stdout.WriteString(line + "\n\n")
}
