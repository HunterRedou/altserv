# Runbook: deployment and controlled restart

## Goal
Deploy a new altserv version without dropping requests or corrupting data.

## Preconditions
- `gofmt`, `go build`, `go vet`, `go test ./...` and the DB-backed race tests
  are green.
- The image is built from a clean commit and tagged with the commit digest.
- A verified backup exists. For a schema change, the restore drill passed.
- The migration is backward compatible with the running version (expand and
  contract). If it is not, use a two-step deploy.
- The change was reviewed. No secret is in the image or the repository.

## Build and scan
```bash
docker build -f deployments/docker/Dockerfile -t altserv:"$GIT_SHA" .
docker run --rm altserv:"$GIT_SHA" --help || true
# Scan the image with the operator's approved scanner before pushing.
docker push registry.example.invalid/altserv:"$GIT_SHA"
```

## Database roles
Production uses four roles (WP-04). None is a superuser, has `BYPASSRLS` or
is the RDS master user.

| Role | Login | Use |
| --- | --- | --- |
| `altserv_app` | no | Holds the table grants. The app switches to it with `SET LOCAL ROLE`. |
| `altserv_public` | no | Owns the `SECURITY DEFINER` functions of the public paths and the cross-tenant jobs (migration 029). RLS policies give it only the rows of one function. Only `altserv_migrator` is a member. |
| `altserv_migrator` | yes | Runs goose. Owns the tables, policies and the other functions. |
| `altserv_runtime` | yes | The app connects as this role. Member of `altserv_app` only. |

The app needs no privileged connection. Calls without a tenant context go
through functions owned by `altserv_public` (migration 029):

| Path | Function |
| --- | --- |
| Tenant registration | `public_create_tenant` |
| Login, password reset request | `public_login_user` |
| Session lookup | `public_session_user` |
| MFA login | `public_mfa_challenge` |
| Password reset confirmation | `public_password_reset_token` |
| Session purge job | `purge_expired_auth_rows` |
| Retention review job | `retention_review_candidates` |
| Operator termination | `terminate_tenant` |

Each function sets the key of its rows (email, token hash, tenant id or job
scope) in a transaction-local `app.public_*` setting, and the policies for
`altserv_public` match only that key. The settings have no effect for
`altserv_app` or `altserv_runtime`.

Do the steps in this order:
1. The master user runs `deployments/sql/roles.sql` on the altserv database.
   The file is idempotent. Run it again to rotate a password.
   ```bash
   psql "$MASTER_DB_URL" \
     -v migrator_password="$MIGRATOR_PASSWORD" \
     -v runtime_password="$RUNTIME_PASSWORD" \
     -f deployments/sql/roles.sql
   ```
   The file stops without a change when a variable is missing. A password can
   be a SCRAM-SHA-256 verifier; then the plain password is not in the server
   log.
2. `altserv_migrator` runs goose (next section). Use `MIGRATOR_DB_URL`.
3. The app connects as `altserv_runtime`. Set `DB_URL` to the runtime URL.
   Do not give the app the migrator or master URL.

Keep the master password out of the app runtime and the CI. Use it only for
step 1.

On AWS RDS (WP-08), `docs/runbooks/aws-rds.md` step 7 has the exact commands:
- The master user is `altserv_master`. RDS keeps its password in Secrets
  Manager. The migrator and runtime passwords are in
  `altserv/$ENV/db-migrator` and `altserv/$ENV/db-runtime`.
- The database has no public access. Connect through the SSM admin host with
  `sslmode=verify-full` and the RDS CA bundle.
- Give passwords with `PGPASSWORD` and a keyword DSN
  (`host=... user=... sslmode=verify-full sslrootcert=...`), not in a URL.
- The RDS master is not a superuser. It cannot `SET ROLE` to the roles that
  `roles.sql` makes. To run `TestRuntimeRoleCannotEscalate` and
  `TestRuntimeRolePublicPaths` on RDS, grant the roles for the test only and
  revoke them after the test (`aws-rds.md` step 7.3).

Local development keeps the `postgres` user. The roles are optional there;
migration 029 creates `altserv_public` when it does not exist. To run
`TestRuntimeRoleCannotEscalate` and `TestRuntimeRolePublicPaths`, run step 1
on `altserv_test` as `postgres`. `TestRuntimeRolePublicPaths` connects with
the startup parameter `role=altserv_runtime` and runs the login, MFA, reset,
session, purge, retention and termination paths as that role.

A database that `postgres` migrated has objects owned by `postgres`. Before
`altserv_migrator` can run goose on it, a superuser must give the tables,
sequences, views and functions to `altserv_migrator` (`ALTER ... OWNER TO`).
Start a new database with steps 1 and 2 instead when you can.

Known gaps:
- `POST /reset` (dev only) runs `TRUNCATE tenants CASCADE`. `altserv_runtime`
  has no `TRUNCATE`, so the route needs the dev `postgres` user.
- The VIES sweep (`SelectPendingTenants`, `UpdateTenantStatus`,
  `DeleteTenant` outside a tenant context) sees no rows as
  `altserv_runtime`. A new tenant stays `pending` until an operator runs
  `cmd/tenantadmin`. WP-16 removes VIES.

## Migrations
Run goose before the new application only when the migration is backward
compatible with the old version.
```bash
goose -dir internal/db/sql/schema postgres "$MIGRATOR_DB_URL" status
goose -dir internal/db/sql/schema postgres "$MIGRATOR_DB_URL" up
```
For a destructive or non-backward-compatible change:
1. deploy the expand step
2. deploy the application that writes both shapes
3. backfill
4. deploy the application that reads the new shape
5. deploy the contract step in a later release

Never run a destructive migration and the code that depends on it in the same
step without a tested rollback.

## Synthetic development data (development only)

A fresh development database can be filled with one coherent demo tenant:

```bash
DEV_SEED_PASSWORD='a-long-demo-password' go run ./cmd/devseed
```

- The command refuses to run unless `PLATFORM=dev`. Never run it against a
  production database.
- It creates a tenant, a chef, an employee, a platform admin, a synthetic
  catalog with three services, a contract, an activity rule, two patients,
  assignments, a template and a planned visit.
- The catalog code is `SYNTH-DEMO-2026`, every service code starts with
  `SYNTH-`, and the source note marks the data as synthetic. Do not treat these
  codes as real Brandenburg codes.
- It refuses to run twice. Delete the demo tenant or use a fresh database to
  reseed. A patient key rotation makes the old demo patients unreadable.
- The demo users have no MFA enrolled, so a privileged login goes to MFA
  enrollment first.

Real reference data is loaded with `cmd/catalogimport` after professional
verification, never with `devseed` (ADR-024, ADR-025).

## Rolling restart
The process handles `SIGTERM` in this order:
1. `/readyz` starts returning `503` and the load balancer stops new traffic.
2. The process waits `SHUTDOWN_DRAIN_DELAY` (default 5s).
3. The HTTP server stops accepting connections and waits up to 10s for
   in-flight requests.
4. The process exits.

With systemd:
```bash
systemctl restart altserv
```
With Docker Compose:
```bash
docker compose -f deployments/docker/docker-compose.yml up -d --no-deps app
```
With Kubernetes, set `terminationGracePeriodSeconds` to at least
`SHUTDOWN_DRAIN_DELAY + 15s` and use the readiness probe on `/readyz`.

Do not send `SIGKILL` during a normal deploy. It skips the drain and can cut a
report or billing transaction.

## Authentication after deploy
- The migration `internal/db/sql/schema/022_auth_hardening.sql` adds MFA,
  password reset, user disable and the session purge.
- Back up `MFA_ENCRYPTION_KEY` (or the derived key source) with the other
  secrets. A lost MFA key forces every privileged user to re-enroll.
- A `chef` or `platform_admin` without MFA gets a restricted session and must
  enroll before other routes work. Plan the first login for each privileged
  account.
- Tell users to store their recovery codes. There is no support bypass.
- `SESSION_PURGE_INTERVAL` controls the background purge. The default is 1h.
- A password reset token is returned to the issuer. No email is sent. Hand the
  token over out of band.

## Break-glass after deploy
- The migration `internal/db/sql/schema/023_break_glass.sql` adds the
  `break_glass_grants` table. It needs no new secret.
- A `platform_admin` must name the target tenant and patient. Support must know
  both before a request.
- A `chef` of the target tenant must approve. Define an on-call `chef` for out
  of hours.
- Grants last 1 to 60 minutes. The default is 30 minutes.
- A grant is read-only. Do not add a write route.
- Monitor `break_glass.*` audit events and review open grants. Revoke a grant as
  soon as the support case ends.

## Retention and deletion after deploy

- The migration `internal/db/sql/schema/024_retention_deletion.sql` adds the
  retention and deletion tables, RLS, append-only triggers, the review
  function, and `patients.status_changed_at`. Run goose before the new
  application.
- `RETENTION_REVIEW_INTERVAL` controls the background review. The default is
  24h. The minimum is 1h and the maximum is 7d.
- The review job reports candidate counts only. It never deletes or creates
  deletion requests. Monitor `altserv_retention_reviews_total` and
  `altserv_retention_review_candidates_total`.
- No retention period is seeded. The controller must create and confirm a
  policy after professional review.
- Legal holds and deletion requests are chef-only. `platform_admin` is denied.
- The deletion register is append-only. Do not grant update or delete on it.
- The application role needs `DELETE` on `break_glass_grants` so a patient
  deletion can cascade. Migration 024 grants it.

## Tenant termination after deploy

- Migration `internal/db/sql/schema/025_tenant_termination.sql` adds the
  `terminate_tenant(tenant_id)` function and relaxes the audit trigger so a
  DELETE is allowed only when `app.allow_audit_delete = 'true'`.
- Termination is an operator procedure, not an API. Run
  `SELECT terminate_tenant('<tenant uuid>');` as the migration role or a
  member of `altserv_app`. Since migration 029, `PUBLIC` has no `EXECUTE` on
  it, and it runs as `altserv_public` with policies for the one tenant only.
- Export the tenant's audit trail first if the contract requires evidence to
  survive. The function removes the audit rows.
- Back up before terminating. A terminated tenant cannot be restored from the
  live database; restore from backup if needed.
- The append-only trigger still blocks ordinary deletes from `audit_events`.

## Tenant activation and suspension

- Migration `internal/db/sql/schema/028_tenant_suspended.sql` adds the
  `suspended` value to `tenants_status_check`. The values are now `pending`,
  `valid`, `invalid` and `suspended`.
- Only `valid` can log in. Session lookup, MFA login and password reset also
  need `valid`. A suspended tenant keeps all its data.
- Use the operator tool. It does not need VIES:
  ```bash
  go run ./cmd/tenantadmin -tenant "$TENANT_ID" -action activate
  go run ./cmd/tenantadmin -tenant "$TENANT_ID" -action suspend
  ```
  `DB_URL` must be a connection role that is a member of `altserv_app`.
- `activate` sets `valid`. `suspend` sets `suspended`. Existing sessions of a
  suspended tenant stop working at the next request.
- Each change writes one audit event, `tenant.activated` or
  `tenant.suspended`, with the old status and the new status only. The actor
  user id is `NULL`. If the tenant already has the target status, nothing
  changes and no event is written.
- The tool never deletes a tenant. It cannot activate a terminated tenant:
  `terminate_tenant` deletes the row, so the tool reports
  `tenant not found or terminated`.
- The VIES sweep re-checks only `pending` tenants. It does not touch a
  suspended tenant.
- Migration 028 down fails while a tenant is `suspended`. Activate or review
  those tenants first.

## Catalog administration after deploy

- Migration `internal/db/sql/schema/026_catalog_administration.sql` adds
  `create_service_catalog(...)` and `create_service_definition(...)`. Both are
  `SECURITY DEFINER`, owned by the migration role and granted to `altserv_app`.
  The application role keeps `SELECT` only on `service_catalogs` and
  `service_definitions`.
- Only a `platform_admin` may create a catalog or definition through the API.
  A `chef` or `employee` gets `403`. Tenant contracts and activity rules keep
  their existing rules.
- A catalog requires a non-empty `source_note`. It records who verified the
  data. Do not load an invented catalog.
- A definition must sit inside its catalog window. When the catalog has an end
  date, the definition needs one too and it must not extend past the catalog.
- Bulk load with the operator tool:
  ```bash
  go run ./cmd/catalogimport -file catalog.json -tenant "$OPERATOR_TENANT_ID" -dry-run
  go run ./cmd/catalogimport -file catalog.json -tenant "$OPERATOR_TENANT_ID"
  ```
  `DB_URL` must be a connection role that is a member of `altserv_app`. The
  import runs in one transaction and writes one `catalog.imported` audit event.
- The import tool has no logged-in user, so the audit actor user id is `NULL`.
  Run it from a controlled operator account and keep the manifest in change
  control.
- Verify that only `platform_admin` can write:
  ```sql
  SELECT has_table_privilege('altserv_app', 'service_catalogs', 'INSERT'),
         has_table_privilege('altserv_app', 'service_definitions', 'INSERT'),
         has_function_privilege('altserv_app',
           'create_service_catalog(text,text,text,text,timestamp,timestamp)',
           'EXECUTE');
  ```
  The two table checks must be `false`; the function check must be `true`.

## Billing switch

- `BILLING_ENABLED` turns the billing API on or off. The values are `true` and
  `false`. The default is `false`. Any other value stops the app at start.
- The test pilot (D-6) runs with billing off. Leave the variable unset or set
  `BILLING_ENABLED=false`.
- With billing off, these routes are not registered and answer `404` for every
  user, also for a chef:
  `GET|POST /api/reports/{id}/billing`, `GET /api/reports/{id}/billing-runs`,
  `GET /api/billing-runs/{id}`, `POST /api/billing-runs/{id}/approve`,
  `POST /api/billing-runs/{id}/void`, `GET /api/billing-runs/{id}/export.csv`,
  `GET /api/billing-runs/{id}/export.pdf`, `GET|POST /api/billing-rules`,
  `GET /api/billing-transmission`, `POST /api/billing-runs/{id}/transmit`,
  `GET /api/billing-runs/{id}/transmissions`.
- `POST /api/reports/{id}/ready-for-billing` stays available. The report
  status flow does not change.
- The switch does not delete billing data or tables. Turning billing on again
  shows the existing runs, rules and transmissions.
- `GET /api/me` returns `billing_enabled`, so the UI can hide billing.
- Verify after deploy (billing off):
  ```bash
  curl -s -o /dev/null -w '%{http_code}\n' -b "__Host-session=$SESSION" \
    https://altserv.example/api/billing-rules
  ```
  The result must be `404`.
- A change of the switch needs a restart. The routes are built at start.

## Billing transmission after deploy

The checks in this section need `BILLING_ENABLED=true`.

- Migration `internal/db/sql/schema/027_billing_transmission.sql` adds the
  append-only `billing_transmissions` table (ADR-026).
- Production keeps `BILLING_TRANSMISSION_ADAPTER` unset or `unconfigured`.
  `POST /api/billing-runs/{id}/transmit` then answers `503` and sends nothing.
  The app refuses to start with `BILLING_TRANSMISSION_ADAPTER=test` unless
  `PLATFORM=dev`.
- Verify the status endpoint reports the safe adapter:
  ```bash
  curl -fsS -b "__Host-session=$SESSION" https://altserv.example/api/billing-transmission
  ```
  `adapter` must be `unconfigured`.
- Verify that the application role cannot delete an attempt:
  ```sql
  SELECT has_table_privilege('altserv_app', 'billing_transmissions', 'DELETE');
  ```
  The result must be `false`.

## Account mail

- `MAIL_ADAPTER` selects how password-reset and MFA-change mails are sent.
  `none` (default) sends nothing. `log` logs the recipient and subject, never
  the body. The app refuses to start with `MAIL_ADAPTER=log` unless
  `PLATFORM=dev`.
- Until WP-17 adds a provider, production keeps `MAIL_ADAPTER=none`. Users
  then get no reset mail; an admin issues a reset through
  `POST /api/users/{id}/password-reset`.
- `APP_BASE_URL` is the origin for the reset link. It must use `https` when
  `PLATFORM=prod`.

## Verify
```bash
curl -fsS https://altserv.example.invalid/healthz
curl -fsS https://altserv.example.invalid/readyz
curl -fsS -H "Authorization: Bearer $METRICS_TOKEN" \
  https://altserv.example.invalid/metrics | grep -E \
  'altserv_http_requests_total|altserv_http_request_duration|altserv_db_pool|altserv_db_slow_queries'
```
Check:
- `up{job="altserv"} == 1` in Prometheus
- error rate below the alert threshold
- p95 latency unchanged
- pool use below 80 percent
- no new slow-query alert
- an employee login, a privileged MFA login, a patient read and a report read
  work

## Rollback
1. Redeploy the previous image digest.
2. Do not roll back a migration that has already dropped or rewritten data.
   Restore the verified backup instead, or ship a forward fix.
3. If the previous version cannot read the new schema, restore the backup and
   redeploy the matching application version.
4. Record the rollback and the reason.

## Controlled restart for maintenance
1. Announce the window.
2. Check that no billing run is being approved and no report is mid-correction.
3. Take a backup or confirm the latest one.
4. Restart one instance, verify readiness, then continue with the next.
5. Keep the drain enabled even for a maintenance restart.

## Known gaps
- The repository has no Kubernetes manifests. The Docker Compose file is a
  template, not a production orchestrator.
- Image signing and SBOM generation are operator tasks and are not automated
  here.
