# WP-20h: Service search and activities

Status: open
Phase: 4
Depends on: WP-20g

## Goal
An employee finds the right service by plain words and records an activity.

## Read
- `docs/work/WP-20.md`
- `internal/catalog/handler.go`
- `internal/activities/handler.go`
- `internal/templates/handler.go`

## API routes used
- `GET /api/service-definitions`
- `GET /api/service-contracts`
- `GET /api/patients/{id}/activities`
- `POST /api/patients/{id}/activities`
- `GET /api/patients/{id}/templates`

## Do
1. Add a service search with htmx (for example "Windel wechseln").
2. Show code, name and legal area of each hit.
3. Add an activity form: service, contract, time, duration, note.
4. Offer a patient template as a suggestion. It is not a confirmed activity (doc 11).

## Test
- Only valid services and contracts are offered.
- The note is not in the access log.
- Each route: allowed role 200, other roles 403 or 404, missing CSRF 403.

## Done when
- The tests pass and the screen works with devseed data.

## Do not
- Invent service codes. Use synthetic `SYNTH-` data from devseed.

## Notes
