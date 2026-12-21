package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/config"
	"github.com/Volkov-D-A/docs-register-and-track/internal/shared/logger"
)

const logPageSize = 50

var seqReader = &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (api *managementAPI) queryLogs(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var q dto.LogQuery
	if err := decodeJSONLimit(r, &q, 4096); err != nil {
		writeUserError(w, models.NewBadRequest("Некорректный запрос логов"))
		return
	}
	params, ok := logParams(q)
	if !ok {
		writeUserError(w, models.NewBadRequest("Проверьте фильтры логов и период до 7 дней"))
		return
	}
	cfg := api.cfg.Seq
	if !cfg.Enabled || cfg.URL == "" || cfg.ReadKeyFile == "" {
		writeAPIError(w, 503, "logs_disabled", errors.New("Seq read access is not configured"))
		return
	}
	entries, err := readSeq(r.Context(), cfg, params)
	if err != nil {
		// Transport errors can contain the query URL and user-supplied search text.
		writeAPIError(w, 503, "logs_unavailable", errors.New("Seq query failed"))
		return
	}
	writeJSON(w, 200, entries)
}

func logParams(q dto.LogQuery) (url.Values, bool) {
	from, e1 := time.Parse(time.RFC3339, q.From)
	to, e2 := time.Parse(time.RFC3339, q.To)
	if e1 != nil || e2 != nil || !to.After(from) || to.Sub(from) > 7*24*time.Hour || len([]rune(q.Text)) > 200 {
		return nil, false
	}
	params := url.Values{"count": {strconv.Itoa(logPageSize)}, "render": {"true"}, "fromDateUtc": {from.UTC().Format(time.RFC3339Nano)}, "toDateUtc": {to.UTC().Format(time.RFC3339Nano)}}
	var filters []string
	switch q.Source {
	case "":
	case "desktop":
		filters = append(filters, "source = 'desktop'")
	case "server":
		filters = append(filters, "(source is null or source <> 'desktop')")
	default:
		return nil, false
	}
	switch q.Level {
	case "":
	case "INFO", "WARN", "DEBUG", "ERROR", "FATAL", "VERBOSE":
		filters = append(filters, "@Level = '"+q.Level+"'")
	default:
		return nil, false
	}
	if q.UserID != "" {
		id, err := uuid.Parse(q.UserID)
		if err != nil {
			return nil, false
		}
		filters = append(filters, "(app_user_id = '"+id.String()+"' or user_id = '"+id.String()+"' or admin_user_id = '"+id.String()+"')")
	}
	if text := strings.TrimSpace(q.Text); text != "" {
		filters = append(filters, "Contains(@Message, '"+strings.ReplaceAll(text, "'", "''")+"') ci")
	}
	if len(filters) > 0 {
		params.Set("filter", strings.Join(filters, " and "))
	}
	return params, true
}

type seqEvent struct {
	ID, Timestamp, Level, RenderedMessage, Exception string
	Properties                                       []struct {
		Name  string
		Value any
	}
}

func readSeq(ctx context.Context, cfg config.SeqConfig, params url.Values) ([]dto.LogEntry, error) {
	key, err := os.ReadFile(cfg.ReadKeyFile)
	if err != nil || strings.TrimSpace(string(key)) == "" {
		return nil, errors.New("missing Seq read key")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(cfg.URL, "/")+"/api/events?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Seq-ApiKey", strings.TrimSpace(string(key)))
	resp, err := seqReader.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, errors.New("Seq rejected query")
	}
	var events []seqEvent
	if err = json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&events); err != nil {
		return nil, err
	}
	if events == nil || len(events) > logPageSize {
		return nil, errors.New("unexpected Seq response")
	}
	result := make([]dto.LogEntry, 0, len(events))
	for _, event := range events {
		result = append(result, event.entry())
	}
	return result, nil
}

func logText(s string, limit int) string {
	s = logger.RedactText(s)
	if len(s) > limit {
		return strings.ToValidUTF8(s[:limit], "") + "…"
	}
	return s
}

func (e seqEvent) entry() dto.LogEntry {
	out := dto.LogEntry{ID: logText(e.ID, 80), Timestamp: logText(e.Timestamp, 40), Level: logText(e.Level, 24), Source: "server", Message: logText(e.RenderedMessage, 4096), Exception: logText(e.Exception, 4096), Properties: map[string]string{}}
	hasAppUser := false
	for _, p := range e.Properties {
		if s, ok := p.Value.(string); ok {
			switch p.Name {
			case "source":
				if s == "desktop" {
					out.Source = "desktop"
				}
			case "app_user_id", "user_id", "admin_user_id":
				if id, err := uuid.Parse(s); err == nil && (out.UserID == "" || p.Name == "app_user_id" || (p.Name == "user_id" && !hasAppUser)) {
					out.UserID = id.String()
					hasAppUser = p.Name == "app_user_id"
				}
			}
		}
		// Only expose diagnostic scalar properties. Nested data can contain request bodies.
		switch p.Name {
		case "hostname", "request_id", "component", "desktop_component", "desktop_timestamp", "code", "status", "duration_ms", "error", "stack", "desktop_stack", "operation", "method":
			switch v := p.Value.(type) {
			case string:
				out.Properties[p.Name] = logText(v, 384)
			case bool, float64:
				b, _ := json.Marshal(v)
				out.Properties[p.Name] = string(b)
			}
		}
	}
	return out
}
