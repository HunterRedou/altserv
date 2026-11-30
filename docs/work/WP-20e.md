# WP-20e: Assignments

Status: open
Phase: 4
Depends on: WP-20d

## Goal
A chef assigns employees to a patient and revokes assignments.

## Read
- `docs/work/WP-20.md`
- `internal/assignments/handler.go`
- `internal/assignments/model.go`

## API routes used
- `GET /api/patients/{id}/assignments`
- `POST /api/patients/{id}/assignments`
- `POST /api/assignments/{id}/revoke`

## Do
1. List the assignments of a patient with type and validity.
2. Add a form for a regular assignment and a substitute with valid_until.
3. Add a revoke button with a confirm step.

## Test
- An employee cannot assign (403).
- After revoke the employee loses access at once.
- Each route: allowed role 200, other roles 403 or 404, missing CSRF 403.

## Done when
- The tests pass and the screen works with devseed data.

## Do not
- Let an employee assign himself.

## Notes
