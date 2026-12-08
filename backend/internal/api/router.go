// Package api exposes the FieldServicePro REST API over net/http.
package api

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/fieldservicepro/backend/internal/domain"
	"github.com/fieldservicepro/backend/internal/service"
)

type server struct {
	svc *service.Services
	log *slog.Logger
}

// NewRouter builds the HTTP handler for all API routes.
func NewRouter(svc *service.Services, log *slog.Logger) http.Handler {
	s := &server{svc: svc, log: log}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	mux.HandleFunc("POST /api/v1/auth/login", s.login)
	mux.HandleFunc("GET /api/v1/auth/me", s.auth(s.me))

	mux.HandleFunc("GET /api/v1/dashboard/stats", s.auth(s.dashboardStats))

	mux.HandleFunc("GET /api/v1/users", s.auth(s.listUsers))
	mux.HandleFunc("POST /api/v1/users", s.auth(s.createUser))
	mux.HandleFunc("PUT /api/v1/users/{id}", s.auth(s.updateUser))

	mux.HandleFunc("GET /api/v1/customers", s.auth(s.listCustomers))
	mux.HandleFunc("POST /api/v1/customers", s.auth(s.createCustomer))
	mux.HandleFunc("GET /api/v1/customers/{id}", s.auth(s.getCustomer))
	mux.HandleFunc("PUT /api/v1/customers/{id}", s.auth(s.updateCustomer))
	mux.HandleFunc("GET /api/v1/customers/{id}/locations", s.auth(s.listLocations))
	mux.HandleFunc("POST /api/v1/customers/{id}/locations", s.auth(s.createLocation))

	mux.HandleFunc("GET /api/v1/equipment", s.auth(s.listEquipment))
	mux.HandleFunc("POST /api/v1/equipment", s.auth(s.createEquipment))
	mux.HandleFunc("GET /api/v1/equipment/{id}", s.auth(s.getEquipment))
	mux.HandleFunc("PUT /api/v1/equipment/{id}", s.auth(s.updateEquipment))
	mux.HandleFunc("GET /api/v1/equipment/{id}/history", s.auth(s.equipmentHistory))

	mux.HandleFunc("GET /api/v1/parts", s.auth(s.listParts))
	mux.HandleFunc("POST /api/v1/parts", s.auth(s.createPart))
	mux.HandleFunc("GET /api/v1/parts/{id}", s.auth(s.getPart))
	mux.HandleFunc("PUT /api/v1/parts/{id}", s.auth(s.updatePart))
	mux.HandleFunc("POST /api/v1/parts/{id}/adjustments", s.auth(s.adjustPart))
	mux.HandleFunc("GET /api/v1/parts/{id}/movements", s.auth(s.partMovements))

	mux.HandleFunc("GET /api/v1/work-orders", s.auth(s.listWorkOrders))
	mux.HandleFunc("POST /api/v1/work-orders", s.auth(s.createWorkOrder))
	mux.HandleFunc("GET /api/v1/work-orders/{id}", s.auth(s.getWorkOrder))
	mux.HandleFunc("POST /api/v1/work-orders/{id}/assign", s.auth(s.assignWorkOrder))
	mux.HandleFunc("POST /api/v1/work-orders/{id}/schedule", s.auth(s.scheduleWorkOrder))
	mux.HandleFunc("POST /api/v1/work-orders/{id}/status", s.auth(s.transitionWorkOrder))
	mux.HandleFunc("POST /api/v1/work-orders/{id}/complete", s.auth(s.completeWorkOrder))
	mux.HandleFunc("GET /api/v1/work-orders/{id}/report", s.auth(s.getReport))
	mux.HandleFunc("POST /api/v1/work-orders/{id}/parts", s.auth(s.recordParts))
	mux.HandleFunc("GET /api/v1/work-orders/{id}/events", s.auth(s.getEvents))

	return s.logRequests(mux)
}

// auth wraps a handler so it only runs for a valid bearer token of an active user.
func (s *server) auth(next func(http.ResponseWriter, *http.Request, service.Actor)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, ok := bearerToken(r)
		if !ok {
			writeError(w, s.log, domain.Unauthorized("missing bearer token"))
			return
		}
		actor, err := s.svc.Auth.Authenticate(r.Context(), token)
		if err != nil {
			writeError(w, s.log, err)
			return
		}
		next(w, r, actor)
	}
}

func (s *server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		if !strings.HasPrefix(r.URL.Path, "/healthz") {
			s.log.Info("request", "method", r.Method, "path", r.URL.Path, "duration_ms", time.Since(start).Milliseconds())
		}
	})
}
