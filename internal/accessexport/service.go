package accessexport

import (
	"context"
	"errors"
	"time"

	"github.com/HunterRedou/altserv/internal/audit"
	"github.com/HunterRedou/altserv/internal/db"
	"github.com/HunterRedou/altserv/internal/patients"
	"github.com/HunterRedou/altserv/internal/reports"
	"github.com/HunterRedou/altserv/internal/visits"
	"github.com/google/uuid"
)

const (
	exportAction     = "patient.access_export"
	birthDateLayout  = "2006-01-02"
	maxExportVisits  = 5000
	maxExportReports = 5000
	maxExportEvents  = 20000
)

// PatientStore reads one decrypted patient.
type PatientStore interface {
	Get(ctx context.Context, q *db.Queries, tenantID, id uuid.UUID) (patients.Patient, error)
}

// VisitStore lists the visits of one patient.
type VisitStore interface {
	ListByPatient(ctx context.Context, q *db.Queries, tenantID, patientID uuid.UUID, limit int) ([]visits.Visit, error)
}

// ReportStore lists the reports of one patient with their details.
type ReportStore interface {
	ListByPatient(ctx context.Context, q *db.Queries, tenantID, patientID uuid.UUID, limit int) ([]reports.Report, error)
	ListActivities(ctx context.Context, q *db.Queries, tenantID, reportID uuid.UUID) ([]reports.ReportActivity, error)
	ListTransitions(ctx context.Context, q *db.Queries, tenantID, reportID uuid.UUID) ([]reports.ReportTransition, error)
}

// AuditStore lists the audit events about one patient.
type AuditStore interface {
	ListForPatient(ctx context.Context, q *db.Queries, tenantID, patientID uuid.UUID, limit int) ([]audit.EventRecord, error)
}

// Service builds the Art. 15 GDPR access export for one patient.
type Service struct {
	patients PatientStore
	visits   VisitStore
	reports  ReportStore
	events   AuditStore
	audit    audit.Recorder
	now      func() time.Time
}

func NewService(patientStore PatientStore, visitStore VisitStore, reportStore ReportStore, auditStore AuditStore, recorder audit.Recorder) *Service {
	return &Service{
		patients: patientStore,
		visits:   visitStore,
		reports:  reportStore,
		events:   auditStore,
		audit:    recorder,
		now:      time.Now,
	}
}

// Export returns all visits, reports and audit events of one patient. Only a
// chef of the patient's tenant may export. An employee and a platform_admin
// are denied; a patient of another tenant is not found. The export is decrypted
// in memory and never stored. One audit event with ids only records the export.
func (s *Service) Export(ctx context.Context, q *db.Queries, actor Actor, requestID string, patientID uuid.UUID) (Export, error) {
	if actor.Role != "chef" {
		s.recordDenied(ctx, q, actor, requestID)
		return Export{}, ErrForbidden
	}

	patient, err := s.patients.Get(ctx, q, actor.TenantID, patientID)
	if errors.Is(err, patients.ErrNotFound) {
		return Export{}, ErrNotFound
	}
	if err != nil {
		return Export{}, err
	}

	visitRows, err := s.visits.ListByPatient(ctx, q, actor.TenantID, patient.ID, maxExportVisits+1)
	if err != nil {
		return Export{}, err
	}
	if len(visitRows) > maxExportVisits {
		return Export{}, ErrTooLarge
	}

	reportRows, err := s.reports.ListByPatient(ctx, q, actor.TenantID, patient.ID, maxExportReports+1)
	if err != nil {
		return Export{}, err
	}
	if len(reportRows) > maxExportReports {
		return Export{}, ErrTooLarge
	}

	exportReports := make([]Report, 0, len(reportRows))
	for _, report := range reportRows {
		if report.PatientID != patient.ID {
			continue
		}
		report.Activities, err = s.reports.ListActivities(ctx, q, actor.TenantID, report.ID)
		if err != nil {
			return Export{}, err
		}
		transitions, err := s.reports.ListTransitions(ctx, q, actor.TenantID, report.ID)
		if err != nil {
			return Export{}, err
		}
		if transitions == nil {
			transitions = []reports.ReportTransition{}
		}
		exportReports = append(exportReports, Report{Report: report, Transitions: transitions})
	}

	exportVisits := make([]visits.Visit, 0, len(visitRows))
	for _, visit := range visitRows {
		if visit.PatientID == patient.ID {
			exportVisits = append(exportVisits, visit)
		}
	}

	events, err := s.events.ListForPatient(ctx, q, actor.TenantID, patient.ID, maxExportEvents+1)
	if err != nil {
		return Export{}, err
	}
	if len(events) > maxExportEvents {
		return Export{}, ErrTooLarge
	}
	if events == nil {
		events = []audit.EventRecord{}
	}

	if err := s.record(ctx, q, audit.Event{
		TenantID:    actor.TenantID,
		ActorUserID: actor.UserID,
		Action:      exportAction,
		EntityType:  "patient",
		EntityID:    patient.ID,
		RequestID:   requestID,
		Metadata:    map[string]any{"patient_id": patient.ID.String()},
	}); err != nil {
		return Export{}, err
	}

	return Export{
		GeneratedAt: s.now().UTC(),
		Patient: Patient{
			ID:              patient.ID,
			TenantID:        patient.TenantID,
			FirstName:       patient.FirstName,
			LastName:        patient.LastName,
			BirthDate:       patient.BirthDate.Format(birthDateLayout),
			Status:          patient.Status,
			CreatedAt:       patient.CreatedAt,
			UpdatedAt:       patient.UpdatedAt,
			StatusChangedAt: patient.StatusChangedAt,
		},
		Visits:      exportVisits,
		Reports:     exportReports,
		AuditEvents: events,
	}, nil
}

func (s *Service) record(ctx context.Context, q *db.Queries, event audit.Event) error {
	if s.audit == nil {
		return nil
	}
	return s.audit.Record(ctx, q, event)
}

func (s *Service) recordDenied(ctx context.Context, q *db.Queries, actor Actor, requestID string) {
	if actor.TenantID == uuid.Nil {
		return
	}
	// Best effort: a denied request must not turn into a 500.
	_ = s.record(ctx, q, audit.Event{
		TenantID:    actor.TenantID,
		ActorUserID: actor.UserID,
		Action:      "access.denied",
		EntityType:  "patient",
		RequestID:   requestID,
		Metadata:    map[string]any{"attempted_action": exportAction},
	})
}
