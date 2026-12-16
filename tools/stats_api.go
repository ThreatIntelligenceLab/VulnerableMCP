package tools

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

const StatisticsPath = "/api/v1/statistics"

type statisticsResponse struct {
	Data statisticsData `json:"data"`
}

type statisticsData struct {
	GeneratedAt string           `json:"generated_at"`
	Window      statisticsWindow `json:"window"`
	Sessions    sessionStats     `json:"sessions"`
	Events      eventStats       `json:"events"`
}

type statisticsWindow struct {
	From *string `json:"from,omitempty"`
	To   *string `json:"to,omitempty"`
}

type sessionStats struct {
	Total int64 `json:"total"`
}

type eventStats struct {
	Total       int64        `json:"total"`
	ByTool      []namedCount `json:"by_tool"`
	ByEventType []namedCount `json:"by_event_type"`
	ByOutcome   []namedCount `json:"by_outcome"`
}

type namedCount struct {
	Name  string `json:"name"`
	Count int64  `json:"count"`
}

// StatisticsHandler serves read-only, aggregated telemetry. It deliberately
// does not return event arguments, metadata, IPs, or session identifiers.
func (t *Telemetry) StatisticsHandler(apiKey string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != StatisticsPath {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		if apiKey == "" {
			writeAPIError(w, http.StatusServiceUnavailable, "statistics API is not configured")
			return
		}
		if !validAPIKey(r, apiKey) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="statistics"`)
			writeAPIError(w, http.StatusUnauthorized, "invalid or missing API key")
			return
		}

		from, to, err := statisticsWindowFromRequest(r)
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, err.Error())
			return
		}
		result, err := t.statistics(r.Context(), from, to)
		if err != nil {
			writeAPIError(w, http.StatusInternalServerError, "could not read statistics")
			return
		}
		writeJSON(w, http.StatusOK, statisticsResponse{Data: result})
	})
}

func validAPIKey(r *http.Request, expected string) bool {
	provided := strings.TrimSpace(r.Header.Get("X-API-Key"))
	if provided == "" {
		if auth := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(auth, "Bearer ") {
			provided = strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
		}
	}
	return provided != "" && len(provided) == len(expected) && subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) == 1
}

func statisticsWindowFromRequest(r *http.Request) (time.Time, time.Time, error) {
	from, to := time.Time{}, time.Now().UTC()
	var err error
	if raw := r.URL.Query().Get("from"); raw != "" {
		from, err = time.Parse(time.RFC3339, raw)
		if err != nil {
			return time.Time{}, time.Time{}, &queryError{"from must be RFC3339"}
		}
		from = from.UTC()
	}
	if raw := r.URL.Query().Get("to"); raw != "" {
		to, err = time.Parse(time.RFC3339, raw)
		if err != nil {
			return time.Time{}, time.Time{}, &queryError{"to must be RFC3339"}
		}
		to = to.UTC()
	}
	if !from.IsZero() && from.After(to) {
		return time.Time{}, time.Time{}, &queryError{"from must be before or equal to to"}
	}
	return from, to, nil
}

type queryError struct{ message string }

func (e *queryError) Error() string { return e.message }

func (t *Telemetry) statistics(ctx context.Context, from, to time.Time) (statisticsData, error) {
	fromText, toText := "", to.Format(time.RFC3339Nano)
	if !from.IsZero() {
		fromText = from.Format(time.RFC3339Nano)
	}
	where, args := "occurred_at <= ?", []any{toText}
	if fromText != "" {
		where = "occurred_at >= ? AND occurred_at <= ?"
		args = []any{fromText, toText}
	}
	var result statisticsData
	result.GeneratedAt = time.Now().UTC().Format(time.RFC3339Nano)
	if !from.IsZero() {
		v := from.Format(time.RFC3339)
		result.Window.From = &v
	}
	v := to.Format(time.RFC3339)
	result.Window.To = &v
	if err := t.db.QueryRowContext(ctx, "SELECT COUNT(DISTINCT session_id) FROM events WHERE "+where, args...).Scan(&result.Sessions.Total); err != nil {
		return result, err
	}
	if err := t.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM events WHERE "+where, args...).Scan(&result.Events.Total); err != nil {
		return result, err
	}
	for _, spec := range []struct {
		column string
		target *[]namedCount
	}{{"tool", &result.Events.ByTool}, {"event_type", &result.Events.ByEventType}, {"outcome", &result.Events.ByOutcome}} {
		rows, err := t.db.QueryContext(ctx, "SELECT "+spec.column+", COUNT(*) FROM events WHERE "+where+" GROUP BY "+spec.column+" ORDER BY COUNT(*) DESC, "+spec.column+" ASC", args...)
		if err != nil {
			return result, err
		}
		for rows.Next() {
			var item namedCount
			if err := rows.Scan(&item.Name, &item.Count); err != nil {
				rows.Close()
				return result, err
			}
			*spec.target = append(*spec.target, item)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return result, err
		}
		rows.Close()
	}
	return result, nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func writeAPIError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"message": message}})
}
