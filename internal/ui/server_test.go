package ui

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/robertpelloni/freellm/internal/db"
	"github.com/robertpelloni/freellm/internal/engine"
)

func TestHandleRankings(t *testing.T) {
	s := NewUIServer(nil, nil, nil)
	s.UpdateModels(engine.RankedModels{
		{ID: "test-model", Provider: "test-provider", Score: 100},
	})

	req, _ := http.NewRequest("GET", "/api/rankings", nil)
	rr := httptest.NewRecorder()
	handler := http.HandlerFunc(s.handleRankings)

	handler.ServeHTTP(rr, req)

	if status := rr.Code; status != http.StatusOK {
		t.Errorf("handler returned wrong status code: got %v want %v", status, http.StatusOK)
	}

	expected := `[{"id":"test-model","provider":"test-provider","parameters":0,"context_length":0,"latency":0,"score":100,"last_benchmark":"0001-01-01T00:00:00Z","prompt_price":0,"completion_price":0}]`
	if rr.Body.String() != expected+"\n" && rr.Body.String() != expected {
		t.Errorf("handler returned unexpected body: got %v want %v", rr.Body.String(), expected)
	}
}

func TestHandleLogsNilLogger(t *testing.T) {
	s := NewUIServer(nil, nil, nil)
	req, _ := http.NewRequest("GET", "/api/logs", nil)
	rr := httptest.NewRecorder()
	http.HandlerFunc(s.handleLogs).ServeHTTP(rr, req)
	if status := rr.Code; status != http.StatusInternalServerError {
		t.Errorf("handler returned wrong status code: got %v want %v", status, http.StatusInternalServerError)
	}
}

func TestHandleLogsEmptyRingNoDB(t *testing.T) {
	s := NewUIServer(nil, engine.NewEventLogger(10, nil), nil)
	req, _ := http.NewRequest("GET", "/api/logs", nil)
	rr := httptest.NewRecorder()
	http.HandlerFunc(s.handleLogs).ServeHTTP(rr, req)
	if status := rr.Code; status != http.StatusOK {
		t.Fatalf("handler returned wrong status code: got %v want %v", status, http.StatusOK)
	}
	if body := strings.TrimSpace(rr.Body.String()); body != "[]" && body != "null" {
		t.Errorf("expected empty log array, got %v", rr.Body.String())
	}
}

func TestHandleLogsLiveEntriesWin(t *testing.T) {
	logger := engine.NewEventLogger(10, nil)
	logger.Log("hello-ring")
	s := NewUIServer(nil, logger, nil)
	req, _ := http.NewRequest("GET", "/api/logs", nil)
	rr := httptest.NewRecorder()
	http.HandlerFunc(s.handleLogs).ServeHTTP(rr, req)
	if status := rr.Code; status != http.StatusOK {
		t.Fatalf("handler returned wrong status code: got %v want %v", status, http.StatusOK)
	}
	if !strings.Contains(rr.Body.String(), "hello-ring") {
		t.Errorf("expected live ring entry in body, got %v", rr.Body.String())
	}
}

func TestHandleNilGuards500(t *testing.T) {
	s := NewUIServer(nil, engine.NewEventLogger(10, nil), nil)
	cases := []struct {
		name    string
		handler func(http.ResponseWriter, *http.Request)
		target  string
	}{
		{"metrics without DB", s.handleMetrics, "/api/metrics"},
		{"provider health without DB", s.handleProviderHealth, "/api/providers/health"},
		{"savings without DB", s.handleSavings, "/api/savings"},
		{"proxy without backend", s.handleProxy, "/api/proxy/v1/models"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req, _ := http.NewRequest("GET", tc.target, nil)
			rr := httptest.NewRecorder()
			http.HandlerFunc(tc.handler).ServeHTTP(rr, req)
			if status := rr.Code; status != http.StatusInternalServerError {
				t.Errorf("handler returned wrong status code: got %v want %v", status, http.StatusInternalServerError)
			}
		})
	}
}

func TestHandleMethodGuards405(t *testing.T) {
	s := NewUIServer(nil, engine.NewEventLogger(10, nil), nil)
	cases := []struct {
		name    string
		handler func(http.ResponseWriter, *http.Request)
		target  string
	}{
		{"clear skips", s.handleClearSkips, "/api/maintenance/clear-skips"},
		{"clear blacklist", s.handleClearBlacklist, "/api/maintenance/clear-blacklist"},
		{"reset stats", s.handleResetStats, "/api/maintenance/reset-stats"},
		{"model skip", s.handleModelSkip, "/api/models/skip?id=x"},
		{"model blacklist", s.handleModelBlacklist, "/api/models/blacklist?id=x"},
		{"provider toggle", s.handleProviderToggle, "/api/providers/toggle?name=x&enabled=true"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req, _ := http.NewRequest("GET", tc.target, nil)
			rr := httptest.NewRecorder()
			http.HandlerFunc(tc.handler).ServeHTTP(rr, req)
			if status := rr.Code; status != http.StatusMethodNotAllowed {
				t.Errorf("handler returned wrong status code: got %v want %v", status, http.StatusMethodNotAllowed)
			}
		})
	}
}

func TestHandleLogsFallsBackToPersistent(t *testing.T) {
	memdb, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open in-memory db: %v", err)
	}
	defer memdb.Close()
	memdb.SetMaxOpenConns(1)
	if _, err := memdb.Exec(`CREATE TABLE persistent_logs (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		timestamp TIMESTAMP NOT NULL,
		message TEXT
	)`); err != nil {
		t.Fatalf("create persistent_logs: %v", err)
	}
	if err := db.LogPersistent(memdb, "hello-disk"); err != nil {
		t.Fatalf("LogPersistent: %v", err)
	}
	s := NewUIServer(memdb, engine.NewEventLogger(10, nil), nil)
	req, _ := http.NewRequest("GET", "/api/logs", nil)
	rr := httptest.NewRecorder()
	http.HandlerFunc(s.handleLogs).ServeHTTP(rr, req)
	if status := rr.Code; status != http.StatusOK {
		t.Fatalf("handler returned wrong status code: got %v want %v", status, http.StatusOK)
	}
	if !strings.Contains(rr.Body.String(), "hello-disk") {
		t.Errorf("expected persisted entry in body, got %v", rr.Body.String())
	}
}

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	memdb, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open in-memory db: %v", err)
	}
	memdb.SetMaxOpenConns(1)
	t.Cleanup(func() { memdb.Close() })
	return memdb
}

func TestHandleMetricsSuccess(t *testing.T) {
	memdb := openTestDB(t)
	if _, err := memdb.Exec(`CREATE TABLE stability_metrics (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		timestamp TIMESTAMP NOT NULL,
		qpm REAL,
		tps REAL
	)`); err != nil {
		t.Fatalf("create stability_metrics: %v", err)
	}
	if err := db.LogStabilityMetric(memdb, 12.5, 3.25); err != nil {
		t.Fatalf("LogStabilityMetric: %v", err)
	}
	s := NewUIServer(memdb, engine.NewEventLogger(10, nil), nil)
	req, _ := http.NewRequest("GET", "/api/metrics", nil)
	rr := httptest.NewRecorder()
	http.HandlerFunc(s.handleMetrics).ServeHTTP(rr, req)
	if status := rr.Code; status != http.StatusOK {
		t.Fatalf("handler returned wrong status code: got %v want %v", status, http.StatusOK)
	}
	if !strings.Contains(rr.Body.String(), "12.5") {
		t.Errorf("expected qpm in body, got %v", rr.Body.String())
	}
}

func TestHandleSavingsSuccess(t *testing.T) {
	memdb := openTestDB(t)
	if _, err := memdb.Exec(`CREATE TABLE usage (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		model_id TEXT,
		timestamp TIMESTAMP,
		prompt_tokens INTEGER,
		completion_tokens INTEGER,
		cost_saved REAL DEFAULT 0
	)`); err != nil {
		t.Fatalf("create usage: %v", err)
	}
	if _, err := memdb.Exec(`INSERT INTO usage (model_id, timestamp, prompt_tokens, completion_tokens, cost_saved)
		VALUES ('m1', ?, 10, 20, 1.5)`, time.Now()); err != nil {
		t.Fatalf("insert usage: %v", err)
	}
	s := NewUIServer(memdb, engine.NewEventLogger(10, nil), nil)
	req, _ := http.NewRequest("GET", "/api/savings", nil)
	rr := httptest.NewRecorder()
	http.HandlerFunc(s.handleSavings).ServeHTTP(rr, req)
	if status := rr.Code; status != http.StatusOK {
		t.Fatalf("handler returned wrong status code: got %v want %v", status, http.StatusOK)
	}
	if !strings.Contains(rr.Body.String(), "1.5") {
		t.Errorf("expected total in body, got %v", rr.Body.String())
	}
}

func TestHandleProviderHealthSuccess(t *testing.T) {
	memdb := openTestDB(t)
	if _, err := memdb.Exec(`CREATE TABLE providers (
		provider_name TEXT PRIMARY KEY,
		is_free_provider BOOLEAN DEFAULT 1,
		consecutive_empty_cycles INTEGER DEFAULT 0,
		last_checked TIMESTAMP
	)`); err != nil {
		t.Fatalf("create providers: %v", err)
	}
	if _, err := memdb.Exec(`CREATE TABLE probe_history (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		model_id TEXT NOT NULL,
		provider_name TEXT NOT NULL,
		timestamp TIMESTAMP NOT NULL,
		latency REAL,
		success BOOLEAN NOT NULL,
		error_code INTEGER,
		error_message TEXT,
		score REAL DEFAULT 0,
		context_length INTEGER DEFAULT 0,
		parameters INTEGER DEFAULT 0
	)`); err != nil {
		t.Fatalf("create probe_history: %v", err)
	}
	if _, err := memdb.Exec(`INSERT INTO providers (provider_name, is_free_provider) VALUES ('acme', 1)`); err != nil {
		t.Fatalf("insert provider: %v", err)
	}
	if err := db.RecordProbe(memdb, "m1", "acme", 0.5, true, "", 9.0, 0, 0); err != nil {
		t.Fatalf("RecordProbe: %v", err)
	}
	s := NewUIServer(memdb, engine.NewEventLogger(10, nil), nil)
	req, _ := http.NewRequest("GET", "/api/providers/health", nil)
	rr := httptest.NewRecorder()
	http.HandlerFunc(s.handleProviderHealth).ServeHTTP(rr, req)
	if status := rr.Code; status != http.StatusOK {
		t.Fatalf("handler returned wrong status code: got %v want %v", status, http.StatusOK)
	}
	if !strings.Contains(rr.Body.String(), "acme") {
		t.Errorf("expected provider in body, got %v", rr.Body.String())
	}
}

func TestHandleMaintenancePOSTSuccess(t *testing.T) {
	memdb := openTestDB(t)
	if _, err := memdb.Exec(`CREATE TABLE model_history (
		model_id TEXT PRIMARY KEY,
		provider_name TEXT,
		manually_skipped BOOLEAN DEFAULT 0,
		is_blacklisted BOOLEAN DEFAULT 0,
		skip_expiry TIMESTAMP,
		failure_count INTEGER DEFAULT 0,
		retry_after TIMESTAMP,
		avg_latency REAL DEFAULT 0,
		min_latency REAL DEFAULT 999,
		max_latency REAL DEFAULT 0,
		p50_latency REAL DEFAULT 0,
		p95_latency REAL DEFAULT 0,
		last_success TIMESTAMP,
		last_failure TIMESTAMP,
		total_probes INTEGER DEFAULT 0,
		total_successes INTEGER DEFAULT 0,
		total_failures INTEGER DEFAULT 0,
		consecutive_successes INTEGER DEFAULT 0,
		consecutive_failures INTEGER DEFAULT 0,
		uptime_pct REAL DEFAULT 0,
		score_avg REAL DEFAULT 0,
		score_best REAL DEFAULT 0,
		context_length INTEGER DEFAULT 0,
		parameters INTEGER DEFAULT 0,
		first_seen TIMESTAMP
	)`); err != nil {
		t.Fatalf("create model_history: %v", err)
	}
	if _, err := memdb.Exec(`CREATE TABLE providers (
		provider_name TEXT PRIMARY KEY,
		is_free_provider BOOLEAN DEFAULT 1,
		consecutive_empty_cycles INTEGER DEFAULT 0,
		last_checked TIMESTAMP
	)`); err != nil {
		t.Fatalf("create providers: %v", err)
	}
	if _, err := memdb.Exec(`INSERT INTO providers (provider_name, is_free_provider) VALUES ('acme', 1)`); err != nil {
		t.Fatalf("insert provider: %v", err)
	}
	s := NewUIServer(memdb, engine.NewEventLogger(10, nil), nil)
	cases := []struct {
		name    string
		handler func(http.ResponseWriter, *http.Request)
		target  string
	}{
		{"clear skips", s.handleClearSkips, "/api/maintenance/clear-skips"},
		{"clear blacklist", s.handleClearBlacklist, "/api/maintenance/clear-blacklist"},
		{"reset stats", s.handleResetStats, "/api/maintenance/reset-stats"},
		{"model skip", s.handleModelSkip, "/api/models/skip?id=m1"},
		{"model blacklist", s.handleModelBlacklist, "/api/models/blacklist?id=m1"},
		{"provider toggle", s.handleProviderToggle, "/api/providers/toggle?name=acme&enabled=true"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req, _ := http.NewRequest("POST", tc.target, nil)
			rr := httptest.NewRecorder()
			http.HandlerFunc(tc.handler).ServeHTTP(rr, req)
			if status := rr.Code; status != http.StatusOK {
				t.Errorf("handler returned wrong status code: got %v want %v", status, http.StatusOK)
			}
		})
	}
}

type stubProxy struct{ lastPath string }

func (p *stubProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.lastPath = r.URL.Path
	w.WriteHeader(200)
	w.Write([]byte("proxied"))
}

func TestHandleProxySuccess(t *testing.T) {
	stub := &stubProxy{}
	s := NewUIServer(nil, engine.NewEventLogger(10, nil), stub)
	req, _ := http.NewRequest("GET", "/api/proxy/v1/models", nil)
	rr := httptest.NewRecorder()
	http.HandlerFunc(s.handleProxy).ServeHTTP(rr, req)
	if status := rr.Code; status != http.StatusOK {
		t.Fatalf("handler returned wrong status code: got %v want %v", status, http.StatusOK)
	}
	if !strings.Contains(rr.Body.String(), "proxied") {
		t.Errorf("expected proxied body, got %v", rr.Body.String())
	}
	if stub.lastPath != "/v1/models" {
		t.Errorf("expected stripped path /v1/models, got %v", stub.lastPath)
	}
}

func TestHandleLogWSRejectsNonWS(t *testing.T) {
	s := NewUIServer(nil, engine.NewEventLogger(10, nil), nil)
	req, _ := http.NewRequest("GET", "/ws/logs", nil)
	rr := httptest.NewRecorder()
	http.HandlerFunc(s.handleLogWS).ServeHTTP(rr, req)
	if status := rr.Code; status != http.StatusBadRequest {
		t.Errorf("handler returned wrong status code: got %v want %v", status, http.StatusBadRequest)
	}
}

func TestHandleConfigFileRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "freellm-config.yaml")
	if err := os.WriteFile(path, []byte("port: 4000\n"), 0644); err != nil {
		t.Fatalf("seed config: %v", err)
	}
	s := NewUIServer(nil, engine.NewEventLogger(10, nil), nil)
	s.SetConfigPath(path)

	req, _ := http.NewRequest("GET", "/api/config", nil)
	rr := httptest.NewRecorder()
	http.HandlerFunc(s.handleConfig).ServeHTTP(rr, req)
	if status := rr.Code; status != http.StatusOK {
		t.Fatalf("GET returned wrong status code: got %v want %v", status, http.StatusOK)
	}
	if !strings.Contains(rr.Body.String(), "port: 4000") {
		t.Fatalf("GET returned unexpected body: got %v", rr.Body.String())
	}

	req, _ = http.NewRequest("POST", "/api/config", strings.NewReader("port: 5000\n"))
	rr = httptest.NewRecorder()
	http.HandlerFunc(s.handleConfig).ServeHTTP(rr, req)
	if status := rr.Code; status != http.StatusOK {
		t.Fatalf("POST returned wrong status code: got %v want %v", status, http.StatusOK)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read back config: %v", err)
	}
	if !strings.Contains(string(raw), "port: 5000") {
		t.Errorf("expected updated config on disk, got %v", string(raw))
	}
}

func TestHandleConfigMethodGuard405(t *testing.T) {
	s := NewUIServer(nil, engine.NewEventLogger(10, nil), nil)
	s.SetConfigPath(filepath.Join(t.TempDir(), "freellm-config.yaml"))
	req, _ := http.NewRequest("PUT", "/api/config", nil)
	rr := httptest.NewRecorder()
	http.HandlerFunc(s.handleConfig).ServeHTTP(rr, req)
	if status := rr.Code; status != http.StatusMethodNotAllowed {
		t.Errorf("handler returned wrong status code: got %v want %v", status, http.StatusMethodNotAllowed)
	}
}
