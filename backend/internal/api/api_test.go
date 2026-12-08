package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/fieldservicepro/backend/internal/api"
	"github.com/fieldservicepro/backend/internal/auth"
	"github.com/fieldservicepro/backend/internal/domain"
	"github.com/fieldservicepro/backend/internal/seed"
	"github.com/fieldservicepro/backend/internal/service"
	"github.com/fieldservicepro/backend/internal/store/memory"
)

type testEnv struct {
	handler http.Handler
	svc     *service.Services
	repos   service.Repositories
}

func newEnv(t *testing.T) *testEnv {
	t.Helper()
	ctx := context.Background()
	repos := memory.New().Repositories()
	hasher := auth.NewHasher(1000)
	signer, err := auth.NewSigner("api-test-signing-secret-0123", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	svc := service.NewServices(repos, hasher, signer, time.Now)
	if err := seed.Run(ctx, repos, svc, hasher); err != nil {
		t.Fatalf("seed: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return &testEnv{handler: api.NewRouter(svc, logger), svc: svc, repos: repos}
}

func (e *testEnv) do(t *testing.T, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func (e *testEnv) login(t *testing.T, email, password string) string {
	t.Helper()
	rec := e.do(t, http.MethodPost, "/api/v1/auth/login", "", map[string]string{"email": email, "password": password})
	if rec.Code != http.StatusOK {
		t.Fatalf("login %s: status %d body %s", email, rec.Code, rec.Body.String())
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.Token == "" {
		t.Fatalf("login response without token: %s", rec.Body.String())
	}
	return out.Token
}

func decode(t *testing.T, rec *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
}

func expectStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, want, rec.Body.String())
	}
}

func TestHealthEndpoint(t *testing.T) {
	env := newEnv(t)
	expectStatus(t, env.do(t, http.MethodGet, "/healthz", "", nil), http.StatusOK)
}

func TestProtectedRoutesRequireToken(t *testing.T) {
	env := newEnv(t)
	expectStatus(t, env.do(t, http.MethodGet, "/api/v1/work-orders", "", nil), http.StatusUnauthorized)
	expectStatus(t, env.do(t, http.MethodGet, "/api/v1/work-orders", "not-a-token", nil), http.StatusUnauthorized)
}

func TestLoginRejectsBadPassword(t *testing.T) {
	env := newEnv(t)
	rec := env.do(t, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"email": "dispatcher@fieldservicepro.local", "password": "wrong-password",
	})
	expectStatus(t, rec, http.StatusUnauthorized)
}

func TestTechnicianCannotListUsers(t *testing.T) {
	env := newEnv(t)
	token := env.login(t, "sam@fieldservicepro.local", seed.DemoPassword)
	expectStatus(t, env.do(t, http.MethodGet, "/api/v1/users", token, nil), http.StatusForbidden)
}

func TestValidationErrorShape(t *testing.T) {
	env := newEnv(t)
	token := env.login(t, "dispatcher@fieldservicepro.local", seed.DemoPassword)
	rec := env.do(t, http.MethodPost, "/api/v1/customers", token, map[string]string{"name": "", "email": "bad"})
	expectStatus(t, rec, http.StatusUnprocessableEntity)
	var body struct {
		Error  string            `json:"error"`
		Fields map[string]string `json:"fields"`
	}
	decode(t, rec, &body)
	if body.Error != "validation failed" || body.Fields["name"] == "" || body.Fields["email"] == "" {
		t.Errorf("unexpected validation body: %+v", body)
	}
}

func TestUnknownFieldsAreRejected(t *testing.T) {
	env := newEnv(t)
	token := env.login(t, "dispatcher@fieldservicepro.local", seed.DemoPassword)
	rec := env.do(t, http.MethodPost, "/api/v1/customers", token, map[string]any{"name": "Acme", "bogus": true})
	expectStatus(t, rec, http.StatusBadRequest)
}

func TestCustomerCreateAndPagination(t *testing.T) {
	env := newEnv(t)
	token := env.login(t, "dispatcher@fieldservicepro.local", seed.DemoPassword)
	expectStatus(t, env.do(t, http.MethodPost, "/api/v1/customers", token,
		map[string]string{"name": "Summit Foods", "email": "hello@summit.example"}), http.StatusCreated)

	rec := env.do(t, http.MethodGet, "/api/v1/customers?page=1&page_size=2", token, nil)
	expectStatus(t, rec, http.StatusOK)
	var page struct {
		Items    []map[string]any `json:"items"`
		Total    int              `json:"total"`
		Page     int              `json:"page"`
		PageSize int              `json:"page_size"`
	}
	decode(t, rec, &page)
	if len(page.Items) != 2 || page.Total != 4 || page.PageSize != 2 || page.Page != 1 {
		t.Errorf("pagination = items:%d total:%d page:%d size:%d", len(page.Items), page.Total, page.Page, page.PageSize)
	}
}

func TestWorkOrderFilteringAndInvalidTransition(t *testing.T) {
	env := newEnv(t)
	token := env.login(t, "dispatcher@fieldservicepro.local", seed.DemoPassword)

	rec := env.do(t, http.MethodGet, "/api/v1/work-orders?status=in_progress", token, nil)
	expectStatus(t, rec, http.StatusOK)
	var list struct {
		Items []struct {
			ID     int64  `json:"id"`
			Status string `json:"status"`
		} `json:"items"`
	}
	decode(t, rec, &list)
	if len(list.Items) == 0 {
		t.Fatal("seed should contain an in-progress job")
	}
	for _, it := range list.Items {
		if it.Status != "in_progress" {
			t.Errorf("filter returned status %s", it.Status)
		}
	}

	path := "/api/v1/work-orders/" + strconv.FormatInt(list.Items[0].ID, 10) + "/status"
	expectStatus(t, env.do(t, http.MethodPost, path, token, map[string]string{"status": "scheduled"}), http.StatusConflict)
}

func TestTechnicianSeesOnlyTheirJobs(t *testing.T) {
	env := newEnv(t)
	token := env.login(t, "priya@fieldservicepro.local", seed.DemoPassword)
	rec := env.do(t, http.MethodGet, "/api/v1/work-orders", token, nil)
	expectStatus(t, rec, http.StatusOK)
	var list struct {
		Items []struct {
			TechnicianName string `json:"technician_name"`
		} `json:"items"`
	}
	decode(t, rec, &list)
	if len(list.Items) == 0 {
		t.Fatal("Priya should have at least one job")
	}
	for _, it := range list.Items {
		if it.TechnicianName != "Priya Nair" {
			t.Errorf("technician saw a job assigned to %q", it.TechnicianName)
		}
	}
}

func TestDashboardStatsAndNotFound(t *testing.T) {
	env := newEnv(t)
	token := env.login(t, "admin@fieldservicepro.local", seed.DemoPassword)

	rec := env.do(t, http.MethodGet, "/api/v1/dashboard/stats", token, nil)
	expectStatus(t, rec, http.StatusOK)
	var stats struct {
		Total    int            `json:"total"`
		Overdue  int            `json:"overdue"`
		ByStatus map[string]int `json:"by_status"`
	}
	decode(t, rec, &stats)
	if stats.Total != 8 || stats.Overdue < 1 || stats.ByStatus["in_progress"] != 1 {
		t.Errorf("stats = %+v", stats)
	}

	expectStatus(t, env.do(t, http.MethodGet, "/api/v1/work-orders/999999", token, nil), http.StatusNotFound)
	expectStatus(t, env.do(t, http.MethodGet, "/api/v1/work-orders/abc", token, nil), http.StatusBadRequest)
}

func TestSeedIsIdempotent(t *testing.T) {
	env := newEnv(t)
	hasher := auth.NewHasher(1000)
	before, _ := env.repos.Users.List(context.Background(), usersFilter())
	if err := seed.Run(context.Background(), env.repos, env.svc, hasher); err != nil {
		t.Fatal(err)
	}
	after, _ := env.repos.Users.List(context.Background(), usersFilter())
	if before.Total != after.Total {
		t.Errorf("seed ran twice: users %d -> %d", before.Total, after.Total)
	}
}

func usersFilter() domain.UserFilter {
	return domain.UserFilter{Page: domain.Page{Number: 1, Size: 100}}
}
