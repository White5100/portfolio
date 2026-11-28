package gateway

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/routeproof/server/internal/config"
)

func TestHealthProbesDownstreamsInParallel(t *testing.T) {
	downstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(250 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","commit":"test"}`))
	}))
	defer downstream.Close()

	h := New(config.Config{
		RoutesURL:    downstream.URL,
		SimulatorURL: downstream.URL,
		CheckerURL:   downstream.URL,
		ReportsURL:   downstream.URL,
		Version:      "test",
		Commit:       "test",
	})
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/health", nil)

	start := time.Now()
	h.health(recorder, request)
	elapsed := time.Since(start)

	if recorder.Code != http.StatusOK {
		t.Fatalf("health status = %d", recorder.Code)
	}
	body := recorder.Body.String()
	if !strings.Contains(body, `"status":"ok"`) {
		t.Fatalf("unexpected health body: %s", body)
	}
	if elapsed > 900*time.Millisecond {
		t.Fatalf("health probes ran sequentially: %s", elapsed)
	}
}
