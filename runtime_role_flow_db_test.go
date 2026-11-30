package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/HunterRedou/altserv/internal/auth"
	"github.com/HunterRedou/altserv/internal/db"
	"github.com/HunterRedou/altserv/internal/observability"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
)

const runtimeRoleName = "altserv_runtime"

// TestRuntimeRolePublicPaths checks that the public paths and the
// cross-tenant jobs work when the application connects as altserv_runtime
// (WP-04, migration 029), and that RLS still hides rows without a tenant
// context.
//
// The connection sets role=altserv_runtime as a startup parameter, so it is
// the session default: RESET ROLE in db.WithTenantTx returns to it, not to the
// TEST_DB_URL user. Seeding and checks switch back with SET LOCAL ROLE NONE.
// The test is skipped unless deployments/sql/roles.sql was applied.
func TestRuntimeRolePublicPaths(t *testing.T) {
	dbURL := os.Getenv("TEST_DB_URL")
	if dbURL == "" {
		t.Skip("TEST_DB_URL not set; skipping database integration test")
	}

	admin, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer admin.Close()
	if err := admin.Ping(); err != nil {
		t.Skipf("database not reachable: %v", err)
	}
	var exists bool
	if err := admin.QueryRow("SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = $1)", runtimeRoleName).Scan(&exists); err != nil {
		t.Fatalf("look up %s: %v", runtimeRoleName, err)
	}
	if !exists {
		t.Skipf("role %s does not exist; apply deployments/sql/roles.sql to run this test", runtimeRoleName)
	}

	connConfig, err := pgx.ParseConfig(dbURL)
	if err != nil {
		t.Fatalf("parse TEST_DB_URL: %v", err)
	}
	connConfig.RuntimeParams["role"] = runtimeRoleName
	conn := stdlib.OpenDB(*connConfig)
	defer conn.Close()

	ctx := context.Background()

	cfg, queries, tx := newSessionTestAPIConfig(t, conn)
	defer tx.Rollback()
	cfg.metrics = observability.NewRegistry()
	cfg.platform = "dev" // the reset request returns the token
	handler := cfg.routes()

	asAdmin := func() {
		t.Helper()
		if _, err := tx.ExecContext(ctx, "SET LOCAL ROLE NONE"); err != nil {
			t.Fatalf("set role none: %v", err)
		}
	}
	asRuntime := func() {
		t.Helper()
		if _, err := tx.ExecContext(ctx, "RESET ROLE"); err != nil {
			t.Fatalf("reset role: %v", err)
		}
		requireCurrentUser(t, tx, runtimeRoleName)
	}

	asRuntime()

	t.Run("registration", func(t *testing.T) {
		tenant, err := queries.CreateTenant(ctx, db.CreateTenantParams{
			Email:          "runtime-" + uuid.NewString() + "@example.com",
			Ustid:          "DE123456789",
			Streetname:     "Teststrasse 1",
			Plz:            "10115",
			HashedPassword: "unused",
		})
		if err != nil {
			t.Fatalf("CreateTenant as %s: %v", runtimeRoleName, err)
		}
		if tenant.ID == uuid.Nil || tenant.Status != "pending" {
			t.Fatalf("created tenant = %+v, want an id and status pending", tenant)
		}
	})

	asAdmin()
	tenant := createTenant(t, queries, "valid")
	chef := createUserWithPassword(t, queries, tenant.ID, "chef-"+uuid.NewString()+"@runtime.de", "secret", "chef")
	employee := createUserWithPassword(t, queries, tenant.ID, "employee-"+uuid.NewString()+"@runtime.de", "secret", "employee")
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO retention_policies
		  (tenant_id, category, trigger_event, period_months, status, created_by, confirmed_by, confirmed_at)
		VALUES ($1, 'audit', 'event_created', 1, 'confirmed', $2, $2, clock_timestamp())`,
		tenant.ID, chef.ID); err != nil {
		t.Fatalf("seed retention policy: %v", err)
	}
	asRuntime()

	t.Run("no rows without tenant context", func(t *testing.T) {
		for _, table := range []string{"tenants", "users", "sessions", "audit_events", "retention_policies"} {
			var n int
			if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil {
				t.Fatalf("count %s: %v", table, err)
			}
			if n != 0 {
				t.Errorf("SELECT count(*) FROM %s without tenant context = %d, want 0", table, n)
			}
		}

		// The app.public_* settings do not widen what the runtime role sees;
		// the policies that use them are only for altserv_public.
		if _, err := tx.ExecContext(ctx,
			"SELECT set_config('app.public_email', $1, true), set_config('app.public_scope', 'terminate_tenant', true), set_config('app.public_tenant_id', $2, true)",
			employee.Email, tenant.ID.String()); err != nil {
			t.Fatalf("set app.public_*: %v", err)
		}
		var n int
		if err := tx.QueryRowContext(ctx, "SELECT (SELECT count(*) FROM users) + (SELECT count(*) FROM tenants)").Scan(&n); err != nil {
			t.Fatalf("count with app.public_*: %v", err)
		}
		if n != 0 {
			t.Errorf("rows visible with preset app.public_* settings = %d, want 0", n)
		}
	})

	t.Run("internal functions are not executable", func(t *testing.T) {
		for _, call := range []string{
			"SELECT public_reset_keys('terminate_tenant')",
			"SELECT * FROM purge_expired_auth_rows_unscoped()",
			"SELECT * FROM retention_review_candidates_unscoped(NULL)",
			"SELECT terminate_tenant_unscoped('" + tenant.ID.String() + "')",
		} {
			if _, err := tx.ExecContext(ctx, "SAVEPOINT internal_call"); err != nil {
				t.Fatalf("savepoint: %v", err)
			}
			_, err := tx.ExecContext(ctx, call)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
				t.Errorf("%s: error = %v, want insufficient_privilege (42501)", call, err)
			}
			if _, err := tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT internal_call"); err != nil {
				t.Fatalf("rollback to savepoint: %v", err)
			}
		}
	})

	t.Run("login and session lookup", func(t *testing.T) {
		login := loginAs(t, handler, employee.Email, "secret")
		rec := doRequest(handler, http.MethodGet, "/api/me", "", login.cookie, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /api/me status = %d, body = %s", rec.Code, rec.Body.String())
		}
		requireCurrentUser(t, tx, runtimeRoleName)
	})

	t.Run("mfa login", func(t *testing.T) {
		challenge := requestMFAChallenge(t, handler, chef.Email)
		code, err := auth.TOTPCode(testTOTPSecret(chef.Email), time.Now())
		if err != nil {
			t.Fatalf("TOTPCode: %v", err)
		}
		rec := doRequest(handler, http.MethodPost, "/api/login/mfa",
			fmt.Sprintf(`{"challenge":%q,"code":%q}`, challenge, code), nil, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("MFA login status = %d, body = %s", rec.Code, rec.Body.String())
		}
		login := loginFromRecorder(t, rec)
		rec = doRequest(handler, http.MethodGet, "/api/me", "", login.cookie, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /api/me after MFA status = %d", rec.Code)
		}
	})

	t.Run("password reset", func(t *testing.T) {
		rec := doRequest(handler, http.MethodPost, "/api/password-reset/request",
			fmt.Sprintf(`{"email":%q}`, employee.Email), nil, "")
		if rec.Code != http.StatusAccepted {
			t.Fatalf("reset request status = %d, body = %s", rec.Code, rec.Body.String())
		}
		var issued struct {
			Token string `json:"token"`
		}
		decodeJSON(t, rec, &issued)
		if issued.Token == "" {
			t.Fatal("reset request issued no token; GetByEmail found no user")
		}

		rec = doRequest(handler, http.MethodPost, "/api/password-reset/confirm",
			fmt.Sprintf(`{"token":%q,"password":"new-secret"}`, issued.Token), nil, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("reset confirm status = %d, body = %s", rec.Code, rec.Body.String())
		}
		loginAs(t, handler, employee.Email, "new-secret")
	})

	t.Run("session purge", func(t *testing.T) {
		expiredToken := mustToken(t)
		err := cfg.withTenant(ctx, tenant.ID, func(q *db.Queries) error {
			_, err := q.CreateSession(ctx, db.CreateSessionParams{
				TokenHash: auth.HashToken(expiredToken),
				UserID:    employee.ID,
				TenantID:  tenant.ID,
				CsrfToken: "csrf",
				ExpiresAt: time.Now().Add(-time.Minute),
			})
			return err
		})
		if err != nil {
			t.Fatalf("create expired session: %v", err)
		}

		deleted, err := cfg.purgeExpiredAuthRows(ctx)
		if err != nil {
			t.Fatalf("purge as %s: %v", runtimeRoleName, err)
		}
		if deleted < 1 {
			t.Fatalf("purged %d sessions, want at least 1", deleted)
		}
		asAdmin()
		if n := countRows(t, tx, "SELECT count(*) FROM sessions WHERE token_hash = $1", auth.HashToken(expiredToken)); n != 0 {
			t.Fatalf("expired session still exists")
		}
		if n := countRows(t, tx, "SELECT count(*) FROM audit_events WHERE tenant_id = $1 AND action = 'auth.sessions_purged'", tenant.ID); n < 1 {
			t.Fatal("purge wrote no audit event")
		}
		asRuntime()
	})

	t.Run("retention review", func(t *testing.T) {
		candidates, err := cfg.retentionService.ReviewAllCandidates(ctx, cfg.db)
		if err != nil {
			t.Fatalf("retention review as %s: %v", runtimeRoleName, err)
		}
		found := false
		for _, candidate := range candidates {
			if candidate.TenantID == tenant.ID && candidate.Category == "audit" {
				found = true
			}
		}
		if !found {
			t.Fatalf("retention review returned no audit line for tenant %s: %+v", tenant.ID, candidates)
		}
		asAdmin()
		if n := countRows(t, tx, "SELECT count(*) FROM audit_events WHERE tenant_id = $1 AND action = 'retention.reviewed'", tenant.ID); n < 1 {
			t.Fatal("retention review wrote no audit event")
		}
		asRuntime()
	})

	t.Run("terminate_tenant", func(t *testing.T) {
		asAdmin()
		other := createTenant(t, queries, "valid")
		createUserWithPassword(t, queries, other.ID, "other-"+uuid.NewString()+"@runtime.de", "secret", "employee")
		asRuntime()

		if _, err := tx.ExecContext(ctx, "SELECT terminate_tenant($1)", tenant.ID); err != nil {
			t.Fatalf("terminate_tenant as %s: %v", runtimeRoleName, err)
		}

		asAdmin()
		for _, table := range []string{"users", "sessions", "audit_events", "retention_policies"} {
			if n := countRows(t, tx, "SELECT count(*) FROM "+table+" WHERE tenant_id = $1", tenant.ID); n != 0 {
				t.Errorf("%s has %d rows of the terminated tenant, want 0", table, n)
			}
		}
		if n := countRows(t, tx, "SELECT count(*) FROM tenants WHERE id = $1", tenant.ID); n != 0 {
			t.Error("terminated tenant row still exists")
		}
		if n := countRows(t, tx, "SELECT count(*) FROM users WHERE tenant_id = $1", other.ID); n != 1 {
			t.Errorf("other tenant has %d users after termination, want 1", n)
		}
		asRuntime()
	})
}

func requireCurrentUser(t *testing.T, tx *sql.Tx, want string) {
	t.Helper()
	var got string
	if err := tx.QueryRow("SELECT current_user").Scan(&got); err != nil {
		t.Fatalf("read current_user: %v", err)
	}
	if got != want {
		t.Fatalf("current_user = %s, want %s", got, want)
	}
}

func countRows(t *testing.T, tx *sql.Tx, query string, args ...any) int {
	t.Helper()
	var n int
	if err := tx.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}
