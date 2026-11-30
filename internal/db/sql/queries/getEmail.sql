-- name: GetByEmail :one
-- Public path (login, password reset request). It runs without a tenant
-- context, so it goes through the SECURITY DEFINER function of migration 029.
SELECT * FROM public_login_user(sqlc.arg(email)::text);
