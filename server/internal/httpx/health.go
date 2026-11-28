package httpx

import (
	"context"
	"net/http"
	"time"
)

type healthResponse struct {
	Service string `json:"service"`
	Status  string `json:"status"`
	Version string `json:"version"`
	Commit  string `json:"commit"`
	DB      string `json:"db"`
	Time    string `json:"time"`
}

// HealthHandler returns a health handler. dbPing may be nil for stateless
// services.
func HealthHandler(service, version, commit string, dbPing func(context.Context) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		status := "ok"
		dbStatus := "n/a"
		if dbPing != nil {
			ctx, cancel := context.WithTimeout(r.Context(), 800*time.Millisecond)
			defer cancel()
			if err := dbPing(ctx); err != nil {
				status = "degraded"
				dbStatus = "error"
			} else {
				dbStatus = "ok"
			}
		}
		JSON(w, http.StatusOK, healthResponse{
			Service: service,
			Status:  status,
			Version: version,
			Commit:  commit,
			DB:      dbStatus,
			Time:    time.Now().UTC().Format(time.RFC3339),
		})
	}
}
