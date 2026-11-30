-- name: CreateAuditEvent :one
INSERT INTO audit_events (
  tenant_id, actor_user_id, action, entity_type, entity_id, request_id, metadata
)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: ListAuditEvents :many
SELECT *
FROM audit_events
WHERE tenant_id = $1
  AND (sqlc.arg(action)::text = '' OR action = sqlc.arg(action)::text)
  AND (sqlc.arg(entity_type)::text = '' OR entity_type = sqlc.arg(entity_type)::text)
  AND (sqlc.narg(entity_id)::uuid IS NULL OR entity_id = sqlc.narg(entity_id)::uuid)
  AND (sqlc.narg(from_time)::timestamptz IS NULL OR occurred_at >= sqlc.narg(from_time)::timestamptz)
  AND (sqlc.narg(to_time)::timestamptz IS NULL OR occurred_at < sqlc.narg(to_time)::timestamptz)
ORDER BY occurred_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: ListAuditEventsForPatient :many
-- Events about one patient: the patient record itself, events that carry the
-- patient id in the metadata, and events about the patient's visits and
-- reports. Used only by the Art. 15 access export.
SELECT a.*
FROM audit_events a
WHERE a.tenant_id = sqlc.arg(tenant_id)
  AND (
    (a.entity_type = 'patient' AND a.entity_id = sqlc.arg(patient_id)::uuid)
    OR a.metadata->>'patient_id' = sqlc.arg(patient_id)::uuid::text
    OR (a.entity_type = 'visit' AND a.entity_id IN (
      SELECT v.id FROM visits v
      WHERE v.tenant_id = sqlc.arg(tenant_id) AND v.patient_id = sqlc.arg(patient_id)::uuid
    ))
    OR (a.entity_type = 'report' AND a.entity_id IN (
      SELECT r.id FROM reports r
      WHERE r.tenant_id = sqlc.arg(tenant_id) AND r.patient_id = sqlc.arg(patient_id)::uuid
    ))
  )
ORDER BY a.occurred_at ASC, a.id ASC
LIMIT sqlc.arg(row_limit);
