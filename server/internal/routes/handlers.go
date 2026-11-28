package routes

import (
	"errors"
	"net/http"

	"github.com/routeproof/server/internal/httpx"
)

type Handler struct {
	store         *Store
	demoRoutesDir string
}

func NewHandler(store *Store, demoRoutesDir string) *Handler {
	return &Handler{store: store, demoRoutesDir: demoRoutesDir}
}

func (h *Handler) Register(mux *http.ServeMux, internal func(http.Handler) http.Handler) {
	mux.Handle("GET /internal/routes", internal(http.HandlerFunc(h.list)))
	mux.Handle("GET /internal/routes/{id}", internal(http.HandlerFunc(h.get)))
	mux.Handle("POST /internal/seed", internal(http.HandlerFunc(h.seed)))
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.List(r.Context())
	if err != nil {
		httpx.Error(w, r, http.StatusServiceUnavailable, "db_unavailable", err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, items)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	route, err := h.store.Get(r.Context(), id)
	if errors.Is(err, ErrNotFound) {
		httpx.Error(w, r, http.StatusNotFound, "not_found", "route not found")
		return
	}
	if err != nil {
		httpx.Error(w, r, http.StatusServiceUnavailable, "db_unavailable", err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, route)
}

func (h *Handler) seed(w http.ResponseWriter, r *http.Request) {
	count, err := h.store.SeedFromDir(r.Context(), h.demoRoutesDir)
	if err != nil {
		httpx.Error(w, r, http.StatusInternalServerError, "seed_failed", err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"seeded": count})
}
