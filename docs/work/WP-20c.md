# WP-20c: Patient list and search

Status: open
Phase: 4
Depends on: WP-20b

## Goal
A chef sees all patients. An employee sees only assigned patients.

## Read
- `docs/work/WP-20.md`
- `internal/patients/handler.go`
- `internal/patients/service.go`

## API routes used
- `GET /api/patients`

## Do
1. Show a table with name, birth date and status.
2. Add a search field with htmx and a 300 ms debounce (doc 10).
3. Show only the results that the service returns.

## Test
- An employee does not see an unassigned patient, also not in search.
- The search term is not in the access log.
- Each route: allowed role 200, other roles 403 or 404, missing CSRF 403.

## Done when
- The tests pass and the screen works with devseed data.

## Do not
- Give a hint about patients that the user cannot see.

## Notes
