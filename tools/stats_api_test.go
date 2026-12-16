package tools

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestStatisticsHandlerRequiresKeyAndReturnsAggregates(t *testing.T) {
	telemetry, err := OpenTelemetry(filepath.Join(t.TempDir(), "stats.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer telemetry.Close()
	_, err = telemetry.db.Exec(`INSERT INTO sessions(id, first_seen, last_seen) VALUES ('session-1', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = telemetry.db.Exec(`INSERT INTO events(occurred_at, session_id, tool, event_type, phase, outcome) VALUES ('2026-01-01T00:00:00Z', 'session-1', 'review_archive', 'tool_call', 'complete', 'success')`)
	if err != nil {
		t.Fatal(err)
	}
	handler := telemetry.StatisticsHandler("test-key")

	unauthorized := httptest.NewRecorder()
	handler.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodGet, StatisticsPath, nil))
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized status = %d, want %d", unauthorized.Code, http.StatusUnauthorized)
	}

	request := httptest.NewRequest(http.MethodGet, StatisticsPath+"?from=2026-01-01T00:00:00Z&to=2026-01-02T00:00:00Z", nil)
	request.Header.Set("Authorization", "Bearer test-key")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("authorized status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}
	var payload struct {
		Data struct {
			Sessions struct {
				Total int64 `json:"total"`
			} `json:"sessions"`
			Events struct {
				Total int64 `json:"total"`
			} `json:"events"`
		} `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Data.Sessions.Total != 1 || payload.Data.Events.Total != 1 {
		t.Fatalf("unexpected aggregate: %+v", payload.Data)
	}
}
