-- name: CreateTenant :one
-- Public registration. It runs without a tenant context, so it goes through
-- the SECURITY DEFINER function of migration 029.
SELECT * FROM public_create_tenant(
  sqlc.arg(email)::text,
  sqlc.arg(ustid)::text,
  sqlc.arg(streetname)::text,
  sqlc.arg(plz)::text,
  sqlc.arg(hashed_password)::text
);
