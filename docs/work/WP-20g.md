# WP-20g: Visits

Status: open
Phase: 4
Depends on: WP-20d

## Goal
A chef plans visits. An employee starts and completes them.

## Read
- `docs/work/WP-20.md`
- `internal/visits/handler.go`
- `internal/visits/model.go`

## API routes used
- `GET /api/patients/{id}/visits`
- `POST /api/patients/{id}/visits`
- `GET /api/visits/{id}`
- `PATCH /api/visits/{id}`
- `POST /api/visits/{id}/start`
- `POST /api/visits/{id}/complete`
- `POST /api/visits/{id}/cancel`

## Do
1. List the visits of a patient.
2. Add a plan form for the chef.
3. Add start and complete buttons for the assigned employee.
4. Show planned and actual times.

## Test
- An unassigned employee cannot start a visit.
- Complete before start fails with a clear message.
- Each route: allowed role 200, other roles 403 or 404, missing CSRF 403.

## Done when
- The tests pass and the screen works with devseed data.

## Do not
- Add a calendar or tour planning (doc 25).

## Notes
