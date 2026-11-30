# WP-20a: UI foundation

Status: open
Phase: 4
Depends on: WP-21

## Goal
A base layout with htmx, a strict CSP, CSRF for htmx requests and the test
banner. The screen cards build on it.

## Read
- `handler_app.go`
- `middleware_security_headers.go`
- `internal/server/router.go`
- `docs/work/WP-20.md`

## Do
1. Add `internal/ui` with `embed`ded templates and static files.
2. Download one pinned htmx release. Store it in `internal/ui/static/`. Write
   the version and the SHA-256 in `internal/ui/static/VERSIONS.md`.
3. Serve the static files from an allowlist, as `handler_app.go` does.
4. Make a base template: header, navigation by role, test banner, content
   block. Use one CSS file. No inline script, no inline style.
5. Send a UI CSP on UI pages only:
   `default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self';
   connect-src 'self'; form-action 'self'; frame-ancestors 'none';
   base-uri 'none'`. Keep the strict CSP on `/api/`.
6. Set `htmx.config.includeIndicatorStyles = false` in a static JS file. The
   default inserts an inline style, which the CSP blocks.
7. Put the CSRF token in a `<meta>` tag. A static JS file adds it as
   `X-CSRF-Token` to every htmx request.
8. Mount the UI under `/ui/`. Redirect `/ui/` to the login page when there is
   no session.

## Test
- The CSP header on `/ui/` matches the policy. `/api/` keeps the old CSP.
- The page has no inline `<script>` or `style=` attribute.
- `/ui/static/` serves only allowlisted files (as `handler_app_test.go`).
- Every page contains the test banner.

## Done when
- An empty logged-in page renders with navigation for chef and employee.

## Do not
- Load anything from another origin.
- Add a JavaScript framework.

## Notes
