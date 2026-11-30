# WP-20i: Report write and submit

Status: open
Phase: 4
Depends on: WP-20h

## Goal
An employee writes a report for a visit and submits it.

## Read
- `docs/work/WP-20.md`
- `internal/reports/handler.go`
- `internal/reports/model.go`

## API routes used
- `GET /api/visits/{id}/reports`
- `POST /api/visits/{id}/reports`
- `GET /api/reports/{id}`
- `PATCH /api/reports/{id}`
- `POST /api/reports/{id}/submit`
- `GET /api/reports/{id}/transitions`

## Do
1. Add a report form: note and the activities of the visit.
2. Add a submit button. After submit the form is read-only.
3. Show a returned report with the return reason and allow a correction.

## Test
- A submitted report cannot be edited in the UI.
- A stale version shows the conflict message.
- Each route: allowed role 200, other roles 403 or 404, missing CSRF 403.

## Done when
- The tests pass and the screen works with devseed data.

## Do not
- Show billing buttons.

## Notes
