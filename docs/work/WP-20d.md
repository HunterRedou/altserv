# WP-20d: Patient detail

Status: open
Phase: 4
Depends on: WP-20c

## Goal
A chef creates and edits a patient.

## Read
- `docs/work/WP-20.md`
- `internal/patients/handler.go`
- `internal/patients/model.go`

## API routes used
- `POST /api/patients`
- `GET /api/patients/{id}`
- `PATCH /api/patients/{id}`

## Do
1. Add a create form and an edit form.
2. Use the version field for optimistic locking. Show a clear message on conflict.
3. Show tabs or links to assignments, visits and reports.

## Test
- An employee cannot open the edit form (403).
- A stale version shows the conflict message.
- Each route: allowed role 200, other roles 403 or 404, missing CSRF 403.

## Done when
- The tests pass and the screen works with devseed data.

## Do not
- Show audit data on this page.

## Notes
