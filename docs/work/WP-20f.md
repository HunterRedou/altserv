# WP-20f: Users

Status: open
Phase: 4
Depends on: WP-20b

## Goal
A chef manages the users of his tenant.

## Read
- `docs/work/WP-20.md`
- `handler_create_user.go`
- `handler_user_disable.go`

## API routes used
- `GET /api/users`
- `POST /api/users`
- `PATCH /api/users/{id}`
- `POST /api/users/{id}/disable`
- `POST /api/users/{id}/enable`
- `POST /api/users/{id}/password-reset`

## Do
1. List users with role and state.
2. Add forms to create a user, change the role, disable and enable.
3. Add a password-reset button.

## Test
- An employee cannot open the page.
- A chef cannot change his own role.
- Each route: allowed role 200, other roles 403 or 404, missing CSRF 403.

## Done when
- The tests pass and the screen works with devseed data.

## Do not
- Offer the role platform_admin in the form.

## Notes
