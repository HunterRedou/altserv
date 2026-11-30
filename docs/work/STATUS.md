# Status

Update one line when a work package, decision or review changes.

Last update: 2026-11-30.

## Done before this plan

| Item | Commit |
| --- | --- |
| Gap item 1: catalog administration | `6f48c8c` |
| Gap item 2: synthetic development seed | `d0fa469` |
| Gap item 6: tests layout, load smoke, security review | `5c70fdd` |
| Gap item 3: billing transmission boundary | `0756c88` |
| Critical fix: `/app/` exposed the working directory | `6c24b1a` |

## Work packages

| ID | Title | Phase | Depends on | Status |
| --- | --- | --- | --- | --- |
| WP-00 | Rotate local keys | 0 | none | done (owner, 2026-11-30) |
| WP-01 | Require DB TLS in prod | 0 | none | done (`df2957c`) |
| WP-02 | Require `METRICS_TOKEN` in prod | 0 | none | done (`5b950da`) |
| WP-03 | HSTS header in prod | 0 | none | done (`1fd6d21`) |
| WP-04 | Separate DB roles | 0 | none | in progress (blocked, see card) |
| WP-05 | Tenant status and manual activation | 0 | none | done (`2bdc85a`) |
| WP-06 | Mail interface and fake mailer | 0 | none | done (`6a7e6cf`) |
| WP-07 | AWS network (CLI runbook) | 2 | D-1 | in progress (owner must run runbook) |
| WP-08 | AWS RDS (CLI runbook) | 2 | WP-07, WP-01, WP-04 | in progress (owner must run runbook after WP-07) |
| WP-09 | App runtime and secrets | 2 | WP-08 | blocked |
| WP-10 | PITR drill script and record | 2 | WP-08, D-2 | blocked |
| WP-11 | Backup alarm | 2 | WP-08 | blocked |
| WP-12 | Staging load test | 2 | WP-09 | blocked |
| WP-13 | Audit sink ADR | 3 | D-1 | blocked |
| WP-14 | Audit sink exporter | 3 | WP-13, WP-09 | blocked |
| WP-15 | Payment provider | 3 | D-3, WP-05 | blocked |
| WP-16 | Remove VIES | 3 | WP-15 | blocked |
| WP-17 | Mail provider adapter | 3 | WP-06, D-1 | blocked |
| WP-18 | Operator-only tenant | 3 | D-7, WP-05 | blocked |
| WP-19 | Art. 15 export | 3 | none | open |
| WP-20 | Pilot UI | 4 | D-5, D-6 | blocked |

## Decisions

| ID | Topic | Status |
| --- | --- | --- |
| D-1 | Hosting | answered; runtime must change: App Runner closed, confirm ECS Express Mode |
| D-2 | RPO and RTO | answered |
| D-3 | Activation and payment | answered |
| D-4 | GDPR roles | partly answered (signer open) |
| D-5 | Pilot UI | partly answered (technology open) |
| D-6 | Pilot scope | answered (test data only; confirm two-stage gate) |
| D-7 | Support model | answered |

## External reviews

| ID | Review | Status |
| --- | --- | --- |
| E-1 | Data protection review | open |
| E-2 | Billing expert | open |
| E-3 | Brandenburg catalog data | open |
| E-4 | Art. 28 contracts | open |
| E-5 | Tax adviser | open |
| E-6 | Penetration test | open |

## Pilot gate

Closed. See `docs/work/gate.md`.
