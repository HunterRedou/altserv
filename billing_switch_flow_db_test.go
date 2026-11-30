package main

import (
	"database/sql"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/HunterRedou/altserv/internal/server"
	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// muxNotFound is the body net/http.ServeMux writes for an unregistered route.
// A billing handler that does not find a record answers JSON instead.
const muxNotFound = "404 page not found"

// TestBillingSwitchHTTPFlow drives the billing switch (WP-21) with a real chef
// session: switched off, every billing route is unknown and /api/me reports
// billing_enabled=false; switched on, the chef reaches the billing handlers.
// ready-for-billing stays registered in both modes.
func TestBillingSwitchHTTPFlow(t *testing.T) {
	dbURL := os.Getenv("TEST_DB_URL")
	if dbURL == "" {
		t.Skip("TEST_DB_URL not set; skipping database integration test")
	}
	conn, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer conn.Close()
	if err := conn.Ping(); err != nil {
		t.Skipf("database not reachable: %v", err)
	}

	cfg, queries, tx := newSessionTestAPIConfig(t, conn)
	defer tx.Rollback()

	suffix := uuid.NewString()[:8]
	tenant := createTenant(t, queries, "valid")
	chef := createUserWithPassword(t, queries, tenant.ID, "switch-chef-"+suffix+"@a.de", "secret", "chef")
	// The session lives in the shared transaction, so it outlives a rebuild of
	// the routes. handlerMe reads the switch from cfg, so each phase sets the
	// switch before it builds its handler and checks /api/me itself.
	login := loginAs(t, cfg.routes(), chef.Email, "secret")

	billingRoutes := []string{
		server.RouteReportBilling,
		server.RouteGenerateBilling,
		server.RouteReportBillingRuns,
		server.RouteBillingRun,
		server.RouteApproveBillingRun,
		server.RouteVoidBillingRun,
		server.RouteExportBillingCSV,
		server.RouteExportBillingPDF,
		server.RouteBillingRules,
		server.RouteCreateBillingRule,
		server.RouteBillingTransmit,
		server.RouteTransmitBillingRun,
		server.RouteBillingRunTransmissions,
	}
	request := func(handler http.Handler, pattern string) (int, string) {
		method, path, _ := strings.Cut(pattern, " ")
		path = strings.ReplaceAll(path, "{id}", uuid.NewString())
		body := ""
		if method != http.MethodGet {
			body = "{}"
		}
		rec := doRequest(handler, method, path, body, login.cookie, login.csrf)
		return rec.Code, rec.Body.String()
	}

	assertMe := func(t *testing.T, handler http.Handler, want bool) {
		t.Helper()
		rec := doRequest(handler, http.MethodGet, "/api/me", "", login.cookie, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("/api/me status = %d, body = %s", rec.Code, rec.Body.String())
		}
		var me struct {
			Email          string `json:"email"`
			BillingEnabled *bool  `json:"billing_enabled"`
		}
		decodeJSON(t, rec, &me)
		if me.BillingEnabled == nil || *me.BillingEnabled != want {
			t.Fatalf("billing_enabled = %v, want %v", me.BillingEnabled, want)
		}
		if me.Email != chef.Email {
			t.Fatalf("email = %q, want %q", me.Email, chef.Email)
		}
	}

	cfg.billingEnabled = false
	off := cfg.routes()

	t.Run("off: billing routes answer 404 for a chef", func(t *testing.T) {
		for _, pattern := range billingRoutes {
			code, body := request(off, pattern)
			if code != http.StatusNotFound || !strings.Contains(body, muxNotFound) {
				t.Errorf("%s: status = %d, body = %q, want unregistered 404", pattern, code, body)
			}
		}
	})

	t.Run("off: ready-for-billing stays registered", func(t *testing.T) {
		_, body := request(off, server.RouteReadyForBillingReport)
		if strings.Contains(body, muxNotFound) {
			t.Fatalf("ready-for-billing is unregistered when billing is off")
		}
	})

	t.Run("off: /api/me shows billing_enabled=false", func(t *testing.T) {
		assertMe(t, off, false)
	})

	cfg.billingEnabled = true
	on := cfg.routes()

	t.Run("on: a chef reaches the billing routes", func(t *testing.T) {
		for _, pattern := range billingRoutes {
			code, body := request(on, pattern)
			if strings.Contains(body, muxNotFound) {
				t.Errorf("%s: status = %d, route is unregistered", pattern, code)
			}
		}
		if code, body := request(on, server.RouteBillingRules); code != http.StatusOK {
			t.Fatalf("billing rules status = %d, body = %s", code, body)
		}
	})

	t.Run("on: /api/me shows billing_enabled=true", func(t *testing.T) {
		assertMe(t, on, true)
	})
}
