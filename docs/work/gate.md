# Pilot gates

There are two stages (D-6). Each stage has its own gate.

```mermaid
flowchart LR
  S1[Stage 1: test pilot<br/>real company, synthetic data] --> G1{{Gate 1}}
  G1 --> S2[Stage 2: live<br/>real patient data]
  S2 --> G2{{Gate 2}}
```

## Gate 1: test pilot

A real care company tests altserv. It uses synthetic data only. Do not open
the test pilot until every line is checked.

### Code and operations

- [ ] WP-04 is done: the app connects as `altserv_runtime`.
- [ ] WP-07 to WP-09 are done: the app runs on AWS with `PLATFORM=prod`.
- [ ] WP-20a to WP-20j are done.
- [ ] WP-21 is done: billing is off and its routes answer 404.
- [ ] The UI shows the banner "Testsystem - keine echten Patientendaten
      eingeben" on every page.
- [ ] The test tenant is activated with `cmd/tenantadmin` (WP-05).
- [ ] The test tenant has synthetic patients only.

### Organisation

- [ ] The test company confirms in writing: it enters no real patient data.
- [ ] The testers get a short privacy note. Their names and email addresses
      are personal data.
- [ ] A named contact exists for bugs and for a by-mistake entry of real data.

### Sign-off

| Role | Name | Date |
| --- | --- | --- |
| Owner | | |
| Test company | | |

## Gate 2: live

Do not use real patient data until Gate 1 is closed and every line below is
checked.

### Code and operations

- [ ] WP-00 to WP-21 are done, or a decision records why a package is not
      necessary.
- [ ] One PITR drill record exists in `docs/drills/` (WP-10). The RTO is in
      the D-2 range (10 to 90 minutes).
- [ ] The backup alarm fired once in a test (WP-11).
- [ ] A staging load test result is recorded (WP-12).
- [ ] The audit sink receives events (WP-14).
- [ ] Production keys come from the secret manager, not from a file (WP-09).
- [ ] The app does not start in prod without DB TLS, `METRICS_TOKEN` and HSTS
      (WP-01 to WP-03).
- [ ] The test banner is removed for the live tenant only.

### Reviews

- [ ] E-1 to E-6 are signed in `docs/compliance/review-record.md`.
- [ ] The penetration test has no open critical or high finding.
- [ ] The Art. 28 agreement with the care company is signed (D-4).

### Decisions

- [ ] D-1 to D-7 have an answer in `docs/work/decisions.md`.

### Sign-off

| Role | Name | Date |
| --- | --- | --- |
| Owner | | |
| Controller (care service) | | |
