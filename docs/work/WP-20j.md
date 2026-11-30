# WP-20j: Approval queue

Status: open
Phase: 4
Depends on: WP-20i

## Goal
A chef approves or returns submitted reports.

## Read
- `docs/work/WP-20.md`
- `internal/reports/handler.go`
- `internal/reports/service.go`

## API routes used
- `GET /api/patients/{id}/reports`
- `GET /api/reports/{id}`
- `POST /api/reports/{id}/approve`
- `POST /api/reports/{id}/return`

## Do
1. List submitted reports of the tenant.
2. Show a report read-only with its activities.
3. Add approve and return buttons. Return needs a reason.

## Test
- An employee cannot approve (403).
- Approve writes one audit event.
- Each route: allowed role 200, other roles 403 or 404, missing CSRF 403.

## Done when
- The tests pass and the screen works with devseed data.

## Do not
- Show `ready-for-billing` while billing is off (WP-21).

## Notes
