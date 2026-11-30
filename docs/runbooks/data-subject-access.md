# Runbook: data-subject access request (Art. 15 GDPR)

## Status

Draft for professional data-protection review (E-1). This is not legal advice.
The controller must confirm the procedure before the first real request.

## Scope

One patient (care recipient) asks for access to the personal data that a
nursing service (tenant) stores about the patient in altserv.

This runbook does not cover:

- requests from employees about their own account data
- requests to the operator about its own contract data (PA-01)
- rectification, erasure or restriction. See
  `docs/compliance/deletion-policy.md` and
  `docs/compliance/processing-activities.md`.

## Roles

| Role | Task |
| --- | --- |
| Tenant `chef` (controller) | Receives and answers the request. Collects the data. Decides on redactions. Sends the answer. |
| Operator (processor) | Supports the controller on written request (Art. 28(3)(e)). Does not answer the data subject. |
| `platform_admin` | Gets no patient data for this procedure. Break-glass access is not a DSAR tool. |
| `employee` | Forwards a request to the `chef`. Does not collect or send data. |

## Deadline

- Answer without undue delay. The limit is one month after receipt
  (Art. 12(3) GDPR).
- The controller can extend the limit by two more months if the request is
  complex. Tell the data subject about the extension and the reason within the
  first month.
- Record the date of receipt. The deadline starts on that date.

## 1. Receive and record the request

1. Record the date of receipt, the channel and the name of the requester.
2. Give the request an internal reference, for example `DSAR-2026-001`.
3. Keep this record outside altserv. Do not write the name of the requester
   into an altserv field, a report note or an audit event.

## 2. Verify the identity

1. Confirm that the requester is the patient or a person with legal authority
   (for example a legal guardian or a holder of a power of attorney).
2. Ask for a copy of the authority document if a representative makes the
   request.
3. Ask for more information only if you have a reasonable doubt
   (Art. 12(6) GDPR). Do not ask for more data than you need.
4. If you cannot verify the identity, do not send data. Tell the requester why.

## 3. Identify the patient

1. Log in as `chef` of the tenant.
2. Search the patient: `GET /api/patients?q=<name>`.
3. Confirm the match with the birth date: `GET /api/patients/{id}`.
4. Write the patient id into the request record.
5. If more than one patient matches, stop. Clear the match with the requester
   first. Do not export data of a second patient.

## 4. Collect the data

Run every request as `chef` in the tenant of the patient. Each read is audited.
Store the results only in the secure location from step 6. Do not store them
on a personal device, in email drafts or in a ticket system.

### 4.1 Export endpoint

If the deployment includes the export endpoint, use it first:

```
GET /api/patients/{id}/access-export
```

It returns in one JSON document:

- the patient master data (decrypted)
- all visits of the patient
- all reports of the patient, with activities and transitions (decrypted
  notes and return reasons)
- the audit events about the patient, its visits and its reports

The endpoint writes one audit event `patient.access_export` with the patient
id only. It does not store the export on the server.

If the endpoint answers `409`, the patient has more rows than one export
can hold. Use the manual reads below.

### 4.2 Manual reads

The endpoint does not cover every category. Collect the rest with these reads.
If the endpoint is not deployed, collect everything with these reads.

| Category | Request | Note |
| --- | --- | --- |
| Master data | `GET /api/patients/{id}` | Name, birth date, status, timestamps. |
| Assignments | `GET /api/patients/{id}/assignments` | Which employee had access, and when. |
| Activities | `GET /api/patients/{id}/activities` | Performed services and notes. |
| Templates | `GET /api/patients/{id}/templates` | Planned care templates. |
| Visits | `GET /api/patients/{id}/visits` | Planned and actual times. |
| Reports | `GET /api/patients/{id}/reports` | Report notes and activities. |
| Report transitions | `GET /api/reports/{id}/transitions` | One call for each report. Return and correction reasons. |
| Billing runs | `GET /api/reports/{id}/billing-runs` | One call for each report, if billing is enabled. |
| Legal holds | `GET /api/legal-holds` | Filter the result by patient id. |
| Deletion requests | `GET /api/deletion-requests` | Filter the result by patient id. |
| Audit events | `GET /api/audit-events?entity_type=patient&entity_id={id}&limit=200` | Reads and changes of the patient record. |

The audit read API filters by entity only. Events about visits, reports,
assignments, activities, templates, break-glass grants and deletion requests
carry the patient id in the metadata, not as the entity. To get them without
the export endpoint:

1. Run `GET /api/audit-events?entity_type=visit&entity_id={visit_id}` for each
   visit, and the same for each report.
2. If this is not practical, ask the operator in writing for an extract (see
   section 5).

The list API returns at most 200 rows for each call. Use `from` and `to` to
page through older events.

## 5. Operator support

The operator acts only on a written instruction from the `chef`. The
instruction names the tenant, the patient id and the request reference.

The operator may extract audit events that the read API cannot filter. Audit
metadata holds ids, statuses and counts, so the extract needs no decryption
key. Example, read-only, as the application role, inside the tenant scope:

```sql
BEGIN READ ONLY;
SELECT set_config('app.tenant_id', '<tenant_id>', true);
SELECT id, actor_user_id, action, entity_type, entity_id, occurred_at, metadata
FROM audit_events
WHERE tenant_id = '<tenant_id>'
  AND ((entity_type = 'patient' AND entity_id = '<patient_id>')
    OR metadata->>'patient_id' = '<patient_id>')
ORDER BY occurred_at;
COMMIT;
```

Rules for the operator:

- Do not decrypt patient fields. The controller reads them through the API.
- Do not use break-glass access for a DSAR.
- Send the extract to the `chef` over an encrypted channel. Delete the local
  copy after delivery and record the deletion.
- Record the instruction, the query and the delivery date.

## 6. Review and redact

1. Put all results in one access-restricted folder for this request.
2. Check that every row belongs to the patient id from step 3. Remove rows of
   other patients.
3. Check the rights of others (Art. 15(4) GDPR). Employee ids, actor ids and
   free-text notes can contain data about employees or third parties. Decide
   for each item if you must redact it. Record the decision and the reason.
4. Do not remove data only because it is unfavourable to the service.

## 7. Prepare the answer

The answer contains the copy of the data (Art. 15(3)) and this information
(Art. 15(1) and (2)). Take the content from
`docs/compliance/processing-activities.md` (PA-03 to PA-07):

- the purposes of the processing
- the categories of personal data
- the recipients or categories of recipients
- the planned storage period, or the criteria for it
  (`docs/compliance/retention-policy.md`)
- the right to rectification, erasure, restriction and objection
- the right to lodge a complaint with a supervisory authority
- the source of the data if it was not collected from the patient
- that there is no automated decision-making under Art. 22
- transfers to a third country, if any, and the safeguards

Convert the JSON to a readable form, for example a PDF table. The first copy is
free. Give the copy in a common electronic format if the request arrived
electronically, unless the requester asks for another format.

## 8. Send the answer

1. Use a secure channel: personal handover, registered letter, or an encrypted
   file with the password on a second channel.
2. Do not send health data by plain email.
3. Record the date and the channel.

## 9. Close the request

1. Delete the working folder after delivery. Keep only the request record, the
   redaction decisions and the proof of delivery.
2. Keep the request record for the period the controller defines for
   accountability (Art. 5(2) GDPR).
3. Record lessons learned in this runbook.

## Checklist

- [ ] Date of receipt recorded, deadline calculated
- [ ] Identity verified
- [ ] Patient id confirmed, only one patient
- [ ] Export endpoint run, or manual reads done
- [ ] Categories outside the endpoint collected
- [ ] Audit events about visits and reports collected
- [ ] Rows of other patients removed
- [ ] Rights of others checked, redactions recorded
- [ ] Art. 15(1) information added
- [ ] Answer sent over a secure channel, date recorded
- [ ] Working copy deleted
