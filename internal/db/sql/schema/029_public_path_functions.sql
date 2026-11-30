-- +goose Up
-- WP-04, decision a). The application connects as altserv_runtime, which has
-- no BYPASSRLS. The public paths (tenant registration, login, MFA login,
-- password reset, session lookup) and the cross-tenant jobs run before a
-- tenant context exists, so RLS hides every row from them.
--
-- These paths now go through narrow SECURITY DEFINER functions. The functions
-- are owned by altserv_public: NOLOGIN, NOBYPASSRLS, and not the table owner,
-- so RLS applies to it. The policies below give it only the rows that one
-- function needs. Each function first clears every app.public_* setting and
-- then sets the key of its own rows: an email, a token hash, a user or tenant
-- id, or a job scope. A caller can set these settings too, but they have an
-- effect only while altserv_public runs, and then the function has overwritten
-- them. The function clears them again before it returns.
--
-- deployments/sql/roles.sql creates altserv_public in production, so the
-- migrator needs no CREATEROLE. ALTER ... OWNER TO altserv_public needs SET
-- ROLE altserv_public for the migrator and CREATE on schema public for
-- altserv_public. roles.sql grants both.

-- +goose StatementBegin
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'altserv_public') THEN
    CREATE ROLE altserv_public NOLOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE;
  END IF;
END
$$;
-- +goose StatementEnd

-- Clears the app.public_* settings and sets the job scope. The settings are
-- transaction-local.
-- +goose StatementBegin
CREATE FUNCTION public_reset_keys(p_scope TEXT) RETURNS void
LANGUAGE plpgsql
SET search_path = pg_catalog
AS $$
BEGIN
  PERFORM set_config('app.public_scope', coalesce(p_scope, ''), true);
  PERFORM set_config('app.public_tenant_id', '', true);
  PERFORM set_config('app.public_user_id', '', true);
  PERFORM set_config('app.public_email', '', true);
  PERFORM set_config('app.public_session_hash', '', true);
  PERFORM set_config('app.public_challenge_hash', '', true);
  PERFORM set_config('app.public_reset_hash', '', true);
END;
$$;
-- +goose StatementEnd

-- Row types of the new functions. The views exist only so that sqlc knows the
-- result columns and their nullability. They never return a row and nobody
-- has a grant on them.
CREATE VIEW public_tenant_row WITH (security_invoker = true) AS
  SELECT t.id, t.created_at, t.updated_at, t.email, t.ustid, t.streetname, t.plz, t.status
  FROM tenants t
  WHERE false;

CREATE VIEW public_login_user_row WITH (security_invoker = true) AS
  SELECT u.id, u.tenant_id, u.name, u.email, u.role, u.created_at, u.updated_at,
         u.hashed_password, u.disabled_at, u.mfa_enabled, t.status
  FROM users u
  JOIN tenants t ON t.id = u.tenant_id
  WHERE false;

CREATE VIEW public_session_user_row WITH (security_invoker = true) AS
  SELECT u.id, u.name, u.email, u.role, u.tenant_id, u.mfa_enabled, s.csrf_token
  FROM sessions s
  JOIN users u ON u.id = s.user_id
  WHERE false;

CREATE VIEW public_mfa_challenge_row WITH (security_invoker = true) AS
  SELECT c.token_hash, c.tenant_id, c.user_id, c.purpose, c.expires_at, c.attempts,
         c.consumed_at, u.name, u.email, u.role, u.created_at, u.updated_at,
         u.mfa_secret_enc, u.mfa_secret_key_version, u.mfa_enabled, u.disabled_at,
         t.status AS tenant_status
  FROM mfa_challenges c
  JOIN users u ON u.id = c.user_id AND u.tenant_id = c.tenant_id
  JOIN tenants t ON t.id = c.tenant_id
  WHERE false;

CREATE VIEW public_password_reset_token_row WITH (security_invoker = true) AS
  SELECT r.tenant_id, r.user_id, r.expires_at, r.used_at, u.disabled_at,
         t.status AS tenant_status
  FROM password_reset_tokens r
  JOIN users u ON u.id = r.user_id AND u.tenant_id = r.tenant_id
  JOIN tenants t ON t.id = r.tenant_id
  WHERE false;

REVOKE ALL ON public_tenant_row, public_login_user_row, public_session_user_row,
  public_mfa_challenge_row, public_password_reset_token_row FROM PUBLIC;

-- Public registration inserts a tenant before a session exists. Only the
-- registration function needs this policy now.
ALTER POLICY tenants_public_insert ON tenants TO altserv_public;

-- Rows of the public lookups.
CREATE POLICY tenants_public_lookup ON tenants
  FOR SELECT TO altserv_public
  USING (id = nullif(current_setting('app.public_tenant_id', true), '')::uuid);

CREATE POLICY users_public_lookup ON users
  FOR SELECT TO altserv_public
  USING (
    email = nullif(current_setting('app.public_email', true), '')
    OR id = nullif(current_setting('app.public_user_id', true), '')::uuid
  );

CREATE POLICY sessions_public_lookup ON sessions
  FOR SELECT TO altserv_public
  USING (token_hash = decode(nullif(current_setting('app.public_session_hash', true), ''), 'hex'));

CREATE POLICY mfa_challenges_public_lookup ON mfa_challenges
  FOR SELECT TO altserv_public
  USING (token_hash = decode(nullif(current_setting('app.public_challenge_hash', true), ''), 'hex'));

CREATE POLICY password_reset_tokens_public_lookup ON password_reset_tokens
  FOR SELECT TO altserv_public
  USING (token_hash = decode(nullif(current_setting('app.public_reset_hash', true), ''), 'hex'));

GRANT INSERT (id, created_at, updated_at, email, ustid, streetname, plz, hashed_password)
  ON tenants TO altserv_public;
GRANT SELECT (id, created_at, updated_at, email, ustid, streetname, plz, status)
  ON tenants TO altserv_public;
GRANT SELECT (id, tenant_id, name, email, role, created_at, updated_at, hashed_password,
              disabled_at, mfa_enabled, mfa_secret_enc, mfa_secret_key_version)
  ON users TO altserv_public;
GRANT SELECT (token_hash, user_id, tenant_id, csrf_token, expires_at, revoked_at)
  ON sessions TO altserv_public;
GRANT SELECT (token_hash, tenant_id, user_id, purpose, expires_at, attempts, consumed_at)
  ON mfa_challenges TO altserv_public;
GRANT SELECT (token_hash, tenant_id, user_id, expires_at, used_at)
  ON password_reset_tokens TO altserv_public;

-- Tenant registration. It returns the new tenant without the password hash.
-- +goose StatementBegin
CREATE FUNCTION public_create_tenant(
  p_email TEXT,
  p_ustid TEXT,
  p_streetname TEXT,
  p_plz TEXT,
  p_hashed_password TEXT
) RETURNS SETOF public_tenant_row
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
  v_id UUID := gen_random_uuid();
BEGIN
  PERFORM public.public_reset_keys('');
  PERFORM set_config('app.public_tenant_id', v_id::text, true);

  RETURN QUERY
    INSERT INTO public.tenants AS t (
      id, created_at, updated_at, email, ustid, streetname, plz, hashed_password
    )
    VALUES (v_id, now(), now(), p_email, p_ustid, p_streetname, p_plz, p_hashed_password)
    RETURNING t.id, t.created_at, t.updated_at, t.email, t.ustid, t.streetname, t.plz, t.status;

  PERFORM public.public_reset_keys('');
END;
$$;
-- +goose StatementEnd

-- Login and password reset request: the user with this email and the tenant
-- status. Email is not unique across tenants; like the old query, the first
-- match wins.
-- +goose StatementBegin
CREATE FUNCTION public_login_user(p_email TEXT)
RETURNS SETOF public_login_user_row
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
  v_user_id UUID;
  v_tenant_id UUID;
BEGIN
  PERFORM public.public_reset_keys('');
  PERFORM set_config('app.public_email', coalesce(p_email, ''), true);

  SELECT u.id, u.tenant_id INTO v_user_id, v_tenant_id
  FROM public.users u
  WHERE u.email = p_email
  LIMIT 1;

  IF FOUND THEN
    PERFORM set_config('app.public_tenant_id', v_tenant_id::text, true);

    RETURN QUERY
      SELECT u.id, u.tenant_id, u.name, u.email, u.role, u.created_at, u.updated_at,
             u.hashed_password, u.disabled_at, u.mfa_enabled, t.status
      FROM public.users u
      JOIN public.tenants t ON t.id = u.tenant_id
      WHERE u.id = v_user_id;
  END IF;

  PERFORM public.public_reset_keys('');
END;
$$;
-- +goose StatementEnd

-- Session lookup for middlewareAuth. It returns a row only for a live session
-- of an enabled user in a valid tenant.
-- +goose StatementBegin
CREATE FUNCTION public_session_user(p_token_hash BYTEA)
RETURNS SETOF public_session_user_row
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
  v_user_id UUID;
  v_tenant_id UUID;
  v_csrf_token TEXT;
BEGIN
  PERFORM public.public_reset_keys('');
  PERFORM set_config('app.public_session_hash', coalesce(encode(p_token_hash, 'hex'), ''), true);

  SELECT s.user_id, s.tenant_id, s.csrf_token INTO v_user_id, v_tenant_id, v_csrf_token
  FROM public.sessions s
  WHERE s.token_hash = p_token_hash
    AND s.revoked_at IS NULL
    AND s.expires_at > now();

  IF FOUND THEN
    PERFORM set_config('app.public_user_id', v_user_id::text, true);
    PERFORM set_config('app.public_tenant_id', v_tenant_id::text, true);

    RETURN QUERY
      SELECT u.id, u.name, u.email, u.role, u.tenant_id, u.mfa_enabled, v_csrf_token
      FROM public.users u
      JOIN public.tenants t ON t.id = u.tenant_id
      WHERE u.id = v_user_id
        AND t.status = 'valid'
        AND u.disabled_at IS NULL;
  END IF;

  PERFORM public.public_reset_keys('');
END;
$$;
-- +goose StatementEnd

-- MFA login step two: the challenge, the user and the tenant status.
-- +goose StatementBegin
CREATE FUNCTION public_mfa_challenge(p_token_hash BYTEA)
RETURNS SETOF public_mfa_challenge_row
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
  v_user_id UUID;
  v_tenant_id UUID;
BEGIN
  PERFORM public.public_reset_keys('');
  PERFORM set_config('app.public_challenge_hash', coalesce(encode(p_token_hash, 'hex'), ''), true);

  SELECT c.user_id, c.tenant_id INTO v_user_id, v_tenant_id
  FROM public.mfa_challenges c
  WHERE c.token_hash = p_token_hash;

  IF FOUND THEN
    PERFORM set_config('app.public_user_id', v_user_id::text, true);
    PERFORM set_config('app.public_tenant_id', v_tenant_id::text, true);

    RETURN QUERY
      SELECT c.token_hash, c.tenant_id, c.user_id, c.purpose, c.expires_at, c.attempts,
             c.consumed_at, u.name, u.email, u.role, u.created_at, u.updated_at,
             u.mfa_secret_enc, u.mfa_secret_key_version, u.mfa_enabled, u.disabled_at,
             t.status
      FROM public.mfa_challenges c
      JOIN public.users u ON u.id = c.user_id AND u.tenant_id = c.tenant_id
      JOIN public.tenants t ON t.id = c.tenant_id
      WHERE c.token_hash = p_token_hash;
  END IF;

  PERFORM public.public_reset_keys('');
END;
$$;
-- +goose StatementEnd

-- Password reset confirmation: the token state, the user state and the tenant
-- status.
-- +goose StatementBegin
CREATE FUNCTION public_password_reset_token(p_token_hash BYTEA)
RETURNS SETOF public_password_reset_token_row
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
  v_user_id UUID;
  v_tenant_id UUID;
BEGIN
  PERFORM public.public_reset_keys('');
  PERFORM set_config('app.public_reset_hash', coalesce(encode(p_token_hash, 'hex'), ''), true);

  SELECT r.user_id, r.tenant_id INTO v_user_id, v_tenant_id
  FROM public.password_reset_tokens r
  WHERE r.token_hash = p_token_hash;

  IF FOUND THEN
    PERFORM set_config('app.public_user_id', v_user_id::text, true);
    PERFORM set_config('app.public_tenant_id', v_tenant_id::text, true);

    RETURN QUERY
      SELECT r.tenant_id, r.user_id, r.expires_at, r.used_at, u.disabled_at, t.status
      FROM public.password_reset_tokens r
      JOIN public.users u ON u.id = r.user_id AND u.tenant_id = r.tenant_id
      JOIN public.tenants t ON t.id = r.tenant_id
      WHERE r.token_hash = p_token_hash;
  END IF;

  PERFORM public.public_reset_keys('');
END;
$$;
-- +goose StatementEnd

-- The three SECURITY DEFINER functions of migrations 022, 024 and 025 move to
-- altserv_public. Their bodies stay as they are: each one is renamed to
-- *_unscoped, and a wrapper with the old name and signature sets the job scope
-- and calls it. Only altserv_public may run the *_unscoped functions.
ALTER FUNCTION purge_expired_auth_rows() RENAME TO purge_expired_auth_rows_unscoped;
ALTER FUNCTION retention_review_candidates(UUID) RENAME TO retention_review_candidates_unscoped;
ALTER FUNCTION terminate_tenant(UUID) RENAME TO terminate_tenant_unscoped;

-- The wrappers use CREATE OR REPLACE only because sqlc does not track the
-- rename above and would see a second CREATE FUNCTION.

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION purge_expired_auth_rows() RETURNS TABLE (tenant_id UUID, deleted_count BIGINT)
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
BEGIN
  PERFORM public.public_reset_keys('purge_expired_auth_rows');
  RETURN QUERY SELECT * FROM public.purge_expired_auth_rows_unscoped();
  PERFORM public.public_reset_keys('');
END;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION retention_review_candidates(filter_tenant UUID DEFAULT NULL)
RETURNS TABLE (tenant_id UUID, category TEXT, candidate_count BIGINT)
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
BEGIN
  PERFORM public.public_reset_keys('retention_review_candidates');
  RETURN QUERY SELECT * FROM public.retention_review_candidates_unscoped(filter_tenant);
  PERFORM public.public_reset_keys('');
END;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION terminate_tenant(p_tenant_id UUID) RETURNS void
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
BEGIN
  IF p_tenant_id IS NULL THEN
    RAISE EXCEPTION 'tenant id is required';
  END IF;
  PERFORM public.public_reset_keys('terminate_tenant');
  PERFORM set_config('app.public_tenant_id', p_tenant_id::text, true);
  PERFORM public.terminate_tenant_unscoped(p_tenant_id);
  PERFORM public.public_reset_keys('');
END;
$$;
-- +goose StatementEnd

-- purge_expired_auth_rows: expired or used authentication rows of every
-- tenant, plus one auth.sessions_purged audit event per tenant.
CREATE POLICY sessions_public_purge_select ON sessions
  FOR SELECT TO altserv_public
  USING (
    current_setting('app.public_scope', true) = 'purge_expired_auth_rows'
    AND (expires_at < clock_timestamp() OR revoked_at IS NOT NULL)
  );
CREATE POLICY sessions_public_purge_delete ON sessions
  FOR DELETE TO altserv_public
  USING (
    current_setting('app.public_scope', true) = 'purge_expired_auth_rows'
    AND (expires_at < clock_timestamp() OR revoked_at IS NOT NULL)
  );
CREATE POLICY mfa_challenges_public_purge_select ON mfa_challenges
  FOR SELECT TO altserv_public
  USING (
    current_setting('app.public_scope', true) = 'purge_expired_auth_rows'
    AND (expires_at < clock_timestamp() OR consumed_at IS NOT NULL)
  );
CREATE POLICY mfa_challenges_public_purge_delete ON mfa_challenges
  FOR DELETE TO altserv_public
  USING (
    current_setting('app.public_scope', true) = 'purge_expired_auth_rows'
    AND (expires_at < clock_timestamp() OR consumed_at IS NOT NULL)
  );
CREATE POLICY password_reset_tokens_public_purge_select ON password_reset_tokens
  FOR SELECT TO altserv_public
  USING (
    current_setting('app.public_scope', true) = 'purge_expired_auth_rows'
    AND (expires_at < clock_timestamp() OR used_at IS NOT NULL)
  );
CREATE POLICY password_reset_tokens_public_purge_delete ON password_reset_tokens
  FOR DELETE TO altserv_public
  USING (
    current_setting('app.public_scope', true) = 'purge_expired_auth_rows'
    AND (expires_at < clock_timestamp() OR used_at IS NOT NULL)
  );
CREATE POLICY audit_events_public_purge_insert ON audit_events
  FOR INSERT TO altserv_public
  WITH CHECK (
    current_setting('app.public_scope', true) = 'purge_expired_auth_rows'
    AND action = 'auth.sessions_purged'
  );

GRANT DELETE ON sessions, mfa_challenges, password_reset_tokens TO altserv_public;
GRANT INSERT (tenant_id, actor_user_id, action, entity_type, request_id, metadata)
  ON audit_events TO altserv_public;

-- retention_review_candidates: read-only counts across tenants, plus one
-- retention.reviewed audit event per tenant. The column grants keep patient
-- names and care text out of reach.
-- +goose StatementBegin
DO $$
DECLARE
  t TEXT;
BEGIN
  FOREACH t IN ARRAY ARRAY[
    'retention_policies', 'patients', 'legal_holds', 'billing_runs', 'reports',
    'audit_events', 'patient_assignments', 'break_glass_grants'
  ] LOOP
    EXECUTE format(
      'CREATE POLICY %I ON public.%I FOR SELECT TO altserv_public
         USING (current_setting(''app.public_scope'', true) = ''retention_review_candidates'')',
      t || '_public_retention_select', t);
  END LOOP;
END
$$;
-- +goose StatementEnd

CREATE POLICY audit_events_public_retention_insert ON audit_events
  FOR INSERT TO altserv_public
  WITH CHECK (
    current_setting('app.public_scope', true) = 'retention_review_candidates'
    AND action = 'retention.reviewed'
  );

GRANT SELECT (tenant_id, category, period_months, status) ON retention_policies TO altserv_public;
GRANT SELECT (id, tenant_id, status, status_changed_at) ON patients TO altserv_public;
GRANT SELECT (tenant_id, patient_id, status) ON legal_holds TO altserv_public;
GRANT SELECT (tenant_id, report_id, generated_at) ON billing_runs TO altserv_public;
GRANT SELECT (id, tenant_id, patient_id) ON reports TO altserv_public;
GRANT SELECT (tenant_id, occurred_at) ON audit_events TO altserv_public;
GRANT SELECT (tenant_id, patient_id, revoked_at) ON patient_assignments TO altserv_public;
GRANT SELECT (tenant_id, patient_id, decided_at) ON break_glass_grants TO altserv_public;

-- terminate_tenant: the rows of the one tenant in app.public_tenant_id. The
-- remaining tenant rows cascade with the tenant row; foreign key actions run
-- as the table owner and do not use these policies.
-- +goose StatementBegin
DO $$
DECLARE
  t TEXT;
BEGIN
  FOREACH t IN ARRAY ARRAY[
    'billing_findings', 'billing_lines', 'billing_runs', 'report_activities',
    'reports', 'visits', 'activities', 'template_activities', 'templates',
    'patient_assignments', 'patient_search_tokens', 'break_glass_grants',
    'patients', 'legal_holds', 'retention_policies', 'deletion_requests',
    'deletion_register', 'audit_events'
  ] LOOP
    EXECUTE format(
      'CREATE POLICY %I ON public.%I FOR SELECT TO altserv_public
         USING (current_setting(''app.public_scope'', true) = ''terminate_tenant''
                AND tenant_id = nullif(current_setting(''app.public_tenant_id'', true), '''')::uuid)',
      t || '_public_terminate_select', t);
    EXECUTE format(
      'CREATE POLICY %I ON public.%I FOR DELETE TO altserv_public
         USING (current_setting(''app.public_scope'', true) = ''terminate_tenant''
                AND tenant_id = nullif(current_setting(''app.public_tenant_id'', true), '''')::uuid)',
      t || '_public_terminate_delete', t);
    EXECUTE format('GRANT SELECT (tenant_id), DELETE ON public.%I TO altserv_public', t);
  END LOOP;
END
$$;
-- +goose StatementEnd

-- tenants_public_lookup already allows SELECT of this tenant.
CREATE POLICY tenants_public_terminate_delete ON tenants
  FOR DELETE TO altserv_public
  USING (
    current_setting('app.public_scope', true) = 'terminate_tenant'
    AND id = nullif(current_setting('app.public_tenant_id', true), '')::uuid
  );

GRANT DELETE ON tenants TO altserv_public;

ALTER FUNCTION public_reset_keys(TEXT) OWNER TO altserv_public;
ALTER FUNCTION public_create_tenant(TEXT, TEXT, TEXT, TEXT, TEXT) OWNER TO altserv_public;
ALTER FUNCTION public_login_user(TEXT) OWNER TO altserv_public;
ALTER FUNCTION public_session_user(BYTEA) OWNER TO altserv_public;
ALTER FUNCTION public_mfa_challenge(BYTEA) OWNER TO altserv_public;
ALTER FUNCTION public_password_reset_token(BYTEA) OWNER TO altserv_public;
ALTER FUNCTION purge_expired_auth_rows() OWNER TO altserv_public;
ALTER FUNCTION retention_review_candidates(UUID) OWNER TO altserv_public;
ALTER FUNCTION terminate_tenant(UUID) OWNER TO altserv_public;
ALTER FUNCTION purge_expired_auth_rows_unscoped() OWNER TO altserv_public;
ALTER FUNCTION retention_review_candidates_unscoped(UUID) OWNER TO altserv_public;
ALTER FUNCTION terminate_tenant_unscoped(UUID) OWNER TO altserv_public;

-- Migration 025 left terminate_tenant executable by PUBLIC. REVOKE FROM
-- altserv_app removes the grants of migrations 022, 024 and 025, which moved
-- with the rename.
REVOKE ALL ON FUNCTION public_reset_keys(TEXT) FROM PUBLIC;
REVOKE ALL ON FUNCTION purge_expired_auth_rows_unscoped() FROM PUBLIC, altserv_app;
REVOKE ALL ON FUNCTION retention_review_candidates_unscoped(UUID) FROM PUBLIC, altserv_app;
REVOKE ALL ON FUNCTION terminate_tenant_unscoped(UUID) FROM PUBLIC, altserv_app;

REVOKE ALL ON FUNCTION public_create_tenant(TEXT, TEXT, TEXT, TEXT, TEXT) FROM PUBLIC;
REVOKE ALL ON FUNCTION public_login_user(TEXT) FROM PUBLIC;
REVOKE ALL ON FUNCTION public_session_user(BYTEA) FROM PUBLIC;
REVOKE ALL ON FUNCTION public_mfa_challenge(BYTEA) FROM PUBLIC;
REVOKE ALL ON FUNCTION public_password_reset_token(BYTEA) FROM PUBLIC;
REVOKE ALL ON FUNCTION purge_expired_auth_rows() FROM PUBLIC;
REVOKE ALL ON FUNCTION retention_review_candidates(UUID) FROM PUBLIC;
REVOKE ALL ON FUNCTION terminate_tenant(UUID) FROM PUBLIC;

GRANT EXECUTE ON FUNCTION public_create_tenant(TEXT, TEXT, TEXT, TEXT, TEXT) TO altserv_app;
GRANT EXECUTE ON FUNCTION public_login_user(TEXT) TO altserv_app;
GRANT EXECUTE ON FUNCTION public_session_user(BYTEA) TO altserv_app;
GRANT EXECUTE ON FUNCTION public_mfa_challenge(BYTEA) TO altserv_app;
GRANT EXECUTE ON FUNCTION public_password_reset_token(BYTEA) TO altserv_app;
GRANT EXECUTE ON FUNCTION purge_expired_auth_rows() TO altserv_app;
GRANT EXECUTE ON FUNCTION retention_review_candidates(UUID) TO altserv_app;
GRANT EXECUTE ON FUNCTION terminate_tenant(UUID) TO altserv_app;

-- +goose Down
DROP FUNCTION IF EXISTS terminate_tenant(UUID);
DROP FUNCTION IF EXISTS retention_review_candidates(UUID);
DROP FUNCTION IF EXISTS purge_expired_auth_rows();

ALTER FUNCTION terminate_tenant_unscoped(UUID) OWNER TO CURRENT_USER;
ALTER FUNCTION retention_review_candidates_unscoped(UUID) OWNER TO CURRENT_USER;
ALTER FUNCTION purge_expired_auth_rows_unscoped() OWNER TO CURRENT_USER;

ALTER FUNCTION terminate_tenant_unscoped(UUID) RENAME TO terminate_tenant;
ALTER FUNCTION retention_review_candidates_unscoped(UUID) RENAME TO retention_review_candidates;
ALTER FUNCTION purge_expired_auth_rows_unscoped() RENAME TO purge_expired_auth_rows;

-- Restore the grants of migrations 022, 024 and 025.
GRANT EXECUTE ON FUNCTION purge_expired_auth_rows() TO altserv_app;
GRANT EXECUTE ON FUNCTION retention_review_candidates(UUID) TO altserv_app;
GRANT EXECUTE ON FUNCTION terminate_tenant(UUID) TO PUBLIC, altserv_app;

DROP FUNCTION IF EXISTS public_password_reset_token(BYTEA);
DROP FUNCTION IF EXISTS public_mfa_challenge(BYTEA);
DROP FUNCTION IF EXISTS public_session_user(BYTEA);
DROP FUNCTION IF EXISTS public_login_user(TEXT);
DROP FUNCTION IF EXISTS public_create_tenant(TEXT, TEXT, TEXT, TEXT, TEXT);
DROP FUNCTION IF EXISTS public_reset_keys(TEXT);

DROP VIEW IF EXISTS public_password_reset_token_row;
DROP VIEW IF EXISTS public_mfa_challenge_row;
DROP VIEW IF EXISTS public_session_user_row;
DROP VIEW IF EXISTS public_login_user_row;
DROP VIEW IF EXISTS public_tenant_row;

-- +goose StatementBegin
DO $$
DECLARE
  p RECORD;
BEGIN
  FOR p IN
    SELECT policyname, tablename FROM pg_policies
    WHERE schemaname = 'public'
      AND 'altserv_public' = ANY (roles)
      AND policyname <> 'tenants_public_insert'
  LOOP
    EXECUTE format('DROP POLICY %I ON public.%I', p.policyname, p.tablename);
  END LOOP;
END
$$;
-- +goose StatementEnd

ALTER POLICY tenants_public_insert ON tenants TO PUBLIC;

-- +goose StatementBegin
DO $$
DECLARE
  t TEXT;
BEGIN
  FOR t IN
    SELECT DISTINCT table_name FROM information_schema.column_privileges
    WHERE grantee = 'altserv_public' AND table_schema = 'public'
    UNION
    SELECT DISTINCT table_name FROM information_schema.table_privileges
    WHERE grantee = 'altserv_public' AND table_schema = 'public'
  LOOP
    EXECUTE format('REVOKE ALL ON public.%I FROM altserv_public', t);
  END LOOP;
END
$$;
-- +goose StatementEnd

-- The role is not dropped, like altserv_app in migration 012.
