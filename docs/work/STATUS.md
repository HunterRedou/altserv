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
| WP-04 | Separate DB roles | 0 | none | done (`f34f5b1`) |
| WP-05 | Tenant status and manual activation | 0 | none | done (`2bdc85a`) |
| WP-06 | Mail interface and fake mailer | 0 | none | done (`6a7e6cf`) |
| WP-07 | AWS network (CLI runbook) | 2 | D-1 | in progress (moto test passes; owner must run runbook) |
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
| WP-19 | Art. 15 export | 3 | none | done (`839b58d`) |
| WP-20 | Pilot UI (overview, htmx) | 4 | D-5, D-6 | split into WP-20a to WP-20j |
| WP-20a | UI foundation | 4 | WP-21 | open |
| WP-20b | Login and MFA | 4 | WP-20a | open |
| WP-20c | Patient list and search | 4 | WP-20b | open |
| WP-20d | Patient detail | 4 | WP-20c | open |
| WP-20e | Assignments | 4 | WP-20d | open |
| WP-20f | Users | 4 | WP-20b | open |
| WP-20g | Visits | 4 | WP-20d | open |
| WP-20h | Service search and activities | 4 | WP-20g | open |
| WP-20i | Report write and submit | 4 | WP-20h | open |
| WP-20j | Approval queue | 4 | WP-20i | open |
| WP-21 | Billing switch | 3 | none | done (`165381e`) |
| WP-22 | Visit correction reason out of audit metadata | 3 | none | open (before WP-20a) |
| WP-23 | Keep access.denied audit rows | 3 | none | open (before WP-20a) |

## Decisions

| ID | Topic | Status |
| --- | --- | --- |
| D-1 | Hosting | answered (ECS Express Mode, single-AZ, CLI runbooks) |
| D-2 | RPO and RTO | answered |
| D-3 | Activation and payment | answered |
| D-4 | GDPR roles | answered (owner signs Art. 28) |
| D-5 | Pilot UI | answered (htmx, 9 screens) |
| D-6 | Pilot scope | answered (two stages) |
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

## Pilot gates

Gate 1 (test pilot, synthetic data): closed.
Gate 2 (live, real data): closed.
See `docs/work/gate.md`.
