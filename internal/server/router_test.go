package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNewRouter(t *testing.T) {
	ok := func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}

	auth := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Test-Auth") != "yes" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
	csrf := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
				next.ServeHTTP(w, r)
				return
			}
			if r.Header.Get("X-Test-CSRF") != "yes" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}

	router := NewRouter(Handlers{
		App:                  http.HandlerFunc(ok),
		Health:               ok,
		Ready:                ok,
		Metrics:              ok,
		Reset:                ok,
		Login:                ok,
		LoginMFA:             ok,
		Logout:               ok,
		Me:                   ok,
		Users:                ok,
		Create:               ok,
		Tenant:               ok,
		MFAEnroll:            ok,
		MFAConfirm:           ok,
		MFADisable:           ok,
		MFARecoveryCodes:     ok,
		PasswordResetRequest: ok,
		PasswordResetConfirm: ok,
		UserPasswordReset:    ok,
		DisableUser:          ok,
		EnableUser:           ok,
		PatientCreate:        ok,
		PatientList:          ok,
		PatientGet:           ok,
		Auth:                 auth,
		CSRF:                 csrf,
		RequestID: func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("X-Request-ID", "test-request-id")
				next.ServeHTTP(w, r)
			})
		},
	})

	tests := []struct {
		name   string
		method string
		path   string
		auth   bool
		csrf   bool
		want   int
	}{
		{name: "public login", method: http.MethodPost, path: "/api/login", want: http.StatusOK},
		{name: "public login mfa", method: http.MethodPost, path: "/api/login/mfa", want: http.StatusOK},
		{name: "public password reset request", method: http.MethodPost, path: "/api/password-reset/request", want: http.StatusOK},
		{name: "public password reset confirm", method: http.MethodPost, path: "/api/password-reset/confirm", want: http.StatusOK},
		{name: "public tenant creation", method: http.MethodPost, path: "/api/tenants", want: http.StatusOK},
		{name: "public liveness", method: http.MethodGet, path: "/healthz", want: http.StatusOK},
		{name: "public readiness", method: http.MethodGet, path: "/readyz", want: http.StatusOK},
		{name: "public metrics", method: http.MethodGet, path: "/metrics", want: http.StatusOK},
		{name: "protected route without session", method: http.MethodGet, path: "/api/me", want: http.StatusUnauthorized},
		{name: "protected read with session", method: http.MethodGet, path: "/api/me", auth: true, want: http.StatusOK},
		{name: "protected write without csrf", method: http.MethodPost, path: "/api/users", auth: true, want: http.StatusForbidden},
		{name: "protected write with csrf", method: http.MethodPost, path: "/api/users", auth: true, csrf: true, want: http.StatusOK},
		{name: "mfa enroll needs a session", method: http.MethodPost, path: "/api/mfa/enroll", want: http.StatusUnauthorized},
		{name: "mfa enroll with session and csrf", method: http.MethodPost, path: "/api/mfa/enroll", auth: true, csrf: true, want: http.StatusOK},
		{name: "disable user needs a session", method: http.MethodPost, path: "/api/users/00000000-0000-0000-0000-000000000000/disable", want: http.StatusUnauthorized},
		{name: "unknown route", method: http.MethodGet, path: "/api/nope", want: http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			if tt.auth {
				req.Header.Set("X-Test-Auth", "yes")
			}
			if tt.csrf {
				req.Header.Set("X-Test-CSRF", "yes")
			}
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d", rec.Code, tt.want)
			}
		})
	}
}

// billingRoutes are the routes the billing switch removes (WP-21).
var billingRoutes = []string{
	RouteReportBilling,
	RouteGenerateBilling,
	RouteReportBillingRuns,
	RouteBillingRun,
	RouteApproveBillingRun,
	RouteVoidBillingRun,
	RouteExportBillingCSV,
	RouteExportBillingPDF,
	RouteBillingRules,
	RouteCreateBillingRule,
	RouteBillingTransmit,
	RouteTransmitBillingRun,
	RouteBillingRunTransmissions,
}

// billingTestRouter wires every billing handler to 200. The auth stub accepts
// every request as a logged-in chef, so a 404 can only come from the mux.
func billingTestRouter(enabled bool) http.Handler {
	ok := func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}
	pass := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r)
		})
	}
	return NewRouter(Handlers{
		Health:                ok,
		Ready:                 ok,
		Metrics:               ok,
		Reset:                 ok,
		Tenant:                ok,
		Login:                 ok,
		LoginMFA:              ok,
		PasswordResetRequest:  ok,
		PasswordResetConfirm:  ok,
		Me:                    ok,
		ReportReadyForBilling: ok,
		BillingGenerate:       ok,
		BillingGetActive:      ok,
		BillingListByReport:   ok,
		BillingRunGet:         ok,
		BillingApprove:        ok,
		BillingVoid:           ok,
		BillingExportCSV:      ok,
		BillingExportPDF:      ok,
		BillingRuleList:       ok,
		BillingRuleCreate:     ok,
		BillingTransmission:   ok,
		BillingTransmit:       ok,
		BillingTransmissions:  ok,
		BillingEnabled:        enabled,
		Auth:                  pass,
		CSRF:                  pass,
	})
}

// routeRequest turns a pattern such as "GET /api/billing-runs/{id}" into a
// request with a concrete id.
func routeRequest(t *testing.T, pattern string) *http.Request {
	t.Helper()
	method, path, found := strings.Cut(pattern, " ")
	if !found {
		t.Fatalf("pattern %q has no method", pattern)
	}
	path = strings.ReplaceAll(path, "{id}", "00000000-0000-0000-0000-000000000001")
	return httptest.NewRequest(method, path, nil)
}

func TestBillingRoutesOffByDefault(t *testing.T) {
	// The zero value of Handlers is the default: billing off.
	if (Handlers{}).BillingEnabled {
		t.Fatal("BillingEnabled defaults to true")
	}
	router := billingTestRouter(false)

	for _, pattern := range billingRoutes {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, routeRequest(t, pattern))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: status = %d, want 404", pattern, rec.Code)
		}
	}

	// The report status flow stays the same.
	for _, pattern := range []string{RouteReadyForBillingReport, RouteMe} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, routeRequest(t, pattern))
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status = %d, want 200", pattern, rec.Code)
		}
	}
}

func TestBillingRoutesOn(t *testing.T) {
	router := billingTestRouter(true)

	for _, pattern := range append(billingRoutes, RouteReadyForBillingReport) {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, routeRequest(t, pattern))
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status = %d, want 200", pattern, rec.Code)
		}
	}
}
