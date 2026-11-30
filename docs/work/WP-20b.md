# WP-20b: Login and MFA

Status: open
Phase: 4
Depends on: WP-20a

## Goal
Users log in, finish MFA and log out in the browser.

## Read
- `docs/work/WP-20.md`
- `handler_login.go`
- `handler_mfa.go`
- `middleware_login_rate_limit.go`

## API routes used
- `POST /api/login`
- `POST /api/login/mfa`
- `POST /api/logout`
- `GET /api/me`
- `POST /api/mfa/enroll`
- `POST /api/mfa/confirm`

## Do
1. Show a login form. On a MFA challenge, show the code form.
2. Send a privileged user without MFA to the enrollment page. Show the QR secret once.
3. Show the same error for a wrong email and a wrong password.
4. Add a logout button to the base layout.

## Test
- A wrong password and an unknown email give the same page text.
- The rate limit also works for the UI form.
- After logout the old session cookie gives the login page.
- Each route: allowed role 200, other roles 403 or 404, missing CSRF 403.

## Done when
- The tests pass and the screen works with devseed data.

## Do not
- Show the MFA secret again after confirmation.

## Notes
