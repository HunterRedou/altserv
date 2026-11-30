# ADR-010: Row Level Security as tenant defense in depth

## Problem
Application code can forget a `WHERE tenant_id = ...` clause. A single missed
filter would leak data between care companies.

## Alternatives
- Application filters only
- Separate databases or schemas per tenant
- PostgreSQL Row Level Security in addition to application filters

## Decision
Enable and `FORCE ROW LEVEL SECURITY` on every tenant-bound table. Tenant
queries run in a transaction that executes `SET LOCAL ROLE altserv_app` and
`set_config('app.tenant_id', <uuid>, true)`. Policies compare `tenant_id` with
that transaction-local setting.

`altserv_app` is `NOLOGIN`, `NOSUPERUSER`, `NOBYPASSRLS`. The connection role
is a member of it; the role switch is transaction-local, so pooled connections
return to their original state.

## Reasons
- RLS is a second, independent check behind application filters.
- `FORCE ROW LEVEL SECURITY` also applies the policy to the table owner.
- A missing filter returns zero rows instead of another tenant's rows.
- Composite foreign keys (e.g. `sessions(user_id, tenant_id)`) block
  cross-tenant references at the schema level.

## Consequences
- Tenant-scoped code must go through `db.WithTenant` / `db.WithTenantTx`.
- Public paths (login lookup, tenant registration, session lookup, MFA login,
  reset) and the cross-tenant jobs go through `SECURITY DEFINER` functions
  owned by `altserv_public` (migration 029, WP-04). That role has no
  `BYPASSRLS`; its policies allow only the rows of one function.
- Integration tests must cover positive access, negative isolation, missing
  context and cross-tenant writes.
- Migrations must grant the app role access to new tenant-bound tables.

## Risks
- A query outside a tenant transaction silently sees nothing, which can look
  like missing data during development.
- The functions owned by `altserv_public` are the new exception. A bug in one
  of them can expose the rows that its policies allow. Review them like any
  `SECURITY DEFINER` code.
- The VIES sweep still runs outside a tenant context and sees no rows as
  `altserv_runtime` (removed in WP-16).
- `tenants_public_insert` allows public tenant creation (since migration 029
  only for `altserv_public`); rate limiting and abuse protection are still
  open.

## Open questions
- How do platform admins legitimately read across tenants without weakening
  policies for everyone?
