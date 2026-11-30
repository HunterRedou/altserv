package accessexport

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/HunterRedou/altserv/internal/audit"
	"github.com/HunterRedou/altserv/internal/db"
	"github.com/HunterRedou/altserv/internal/patients"
	"github.com/HunterRedou/altserv/internal/reports"
	"github.com/HunterRedou/altserv/internal/visits"
	"github.com/google/uuid"
)

type fakeStores struct {
	patient     patients.Patient
	patientErr  error
	visits      []visits.Visit
	reports     []reports.Report
	transitions []reports.ReportTransition
	events      []audit.EventRecord
	calls       int
}

func (f *fakeStores) Get(_ context.Context, _ *db.Queries, tenantID, id uuid.UUID) (patients.Patient, error) {
	f.calls++
	if f.patientErr != nil {
		return patients.Patient{}, f.patientErr
	}
	if f.patient.TenantID != tenantID || f.patient.ID != id {
		return patients.Patient{}, patients.ErrNotFound
	}
	return f.patient, nil
}

func (f *fakeStores) visitList(limit int) []visits.Visit {
	if len(f.visits) > limit {
		return f.visits[:limit]
	}
	return f.visits
}

type fakeVisits struct{ *fakeStores }

func (f fakeVisits) ListByPatient(_ context.Context, _ *db.Queries, _, _ uuid.UUID, limit int) ([]visits.Visit, error) {
	f.calls++
	return f.visitList(limit), nil
}

type fakeReports struct{ *fakeStores }

func (f fakeReports) ListByPatient(_ context.Context, _ *db.Queries, _, _ uuid.UUID, _ int) ([]reports.Report, error) {
	f.calls++
	return f.reports, nil
}

func (f fakeReports) ListActivities(_ context.Context, _ *db.Queries, _, reportID uuid.UUID) ([]reports.ReportActivity, error) {
	return []reports.ReportActivity{{ReportID: reportID, Quantity: 1}}, nil
}

func (f fakeReports) ListTransitions(_ context.Context, _ *db.Queries, _, _ uuid.UUID) ([]reports.ReportTransition, error) {
	return f.transitions, nil
}

type fakeEvents struct{ *fakeStores }

func (f fakeEvents) ListForPatient(_ context.Context, _ *db.Queries, _, _ uuid.UUID, _ int) ([]audit.EventRecord, error) {
	f.calls++
	return f.events, nil
}

type fakeRecorder struct {
	events []audit.Event
}

func (f *fakeRecorder) Record(_ context.Context, _ *db.Queries, event audit.Event) error {
	f.events = append(f.events, event)
	return nil
}

func newTestService(stores *fakeStores, recorder *fakeRecorder) *Service {
	service := NewService(stores, fakeVisits{stores}, fakeReports{stores}, fakeEvents{stores}, recorder)
	service.now = func() time.Time { return time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC) }
	return service
}

func testPatient(tenantID uuid.UUID) patients.Patient {
	return patients.Patient{
		ID:        uuid.New(),
		TenantID:  tenantID,
		FirstName: "Anna",
		LastName:  "Exportfrau",
		BirthDate: time.Date(1950, 5, 1, 0, 0, 0, 0, time.UTC),
		Status:    "active",
	}
}

func TestExportIsChefOnly(t *testing.T) {
	tenantID := uuid.New()
	for _, role := range []string{"employee", "platform_admin", ""} {
		t.Run(role, func(t *testing.T) {
			stores := &fakeStores{patient: testPatient(tenantID)}
			recorder := &fakeRecorder{}
			service := newTestService(stores, recorder)

			_, err := service.Export(context.Background(), nil, Actor{UserID: uuid.New(), TenantID: tenantID, Role: role}, "req", stores.patient.ID)
			if !errors.Is(err, ErrForbidden) {
				t.Fatalf("err = %v, want ErrForbidden", err)
			}
			if stores.calls != 0 {
				t.Fatalf("stores called %d times, want 0", stores.calls)
			}
			if len(recorder.events) != 1 || recorder.events[0].Action != "access.denied" {
				t.Fatalf("audit events = %+v, want one denial", recorder.events)
			}
		})
	}
}

func TestExportOtherTenantIsNotFound(t *testing.T) {
	stores := &fakeStores{patient: testPatient(uuid.New())}
	recorder := &fakeRecorder{}
	service := newTestService(stores, recorder)

	_, err := service.Export(context.Background(), nil, Actor{UserID: uuid.New(), TenantID: uuid.New(), Role: "chef"}, "req", stores.patient.ID)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	if len(recorder.events) != 0 {
		t.Fatalf("audit events = %+v, want none", recorder.events)
	}
}

func TestExportContentAndAuditMetadata(t *testing.T) {
	tenantID := uuid.New()
	patient := testPatient(tenantID)
	reportID := uuid.New()
	stores := &fakeStores{
		patient: patient,
		visits: []visits.Visit{
			{ID: uuid.New(), PatientID: patient.ID},
			{ID: uuid.New(), PatientID: uuid.New()},
		},
		reports: []reports.Report{
			{ID: reportID, PatientID: patient.ID, Note: "Bericht"},
			{ID: uuid.New(), PatientID: uuid.New(), Note: "fremd"},
		},
		transitions: []reports.ReportTransition{{ReportID: reportID, Reason: "Grund"}},
		events:      []audit.EventRecord{{Action: "patient.created"}},
	}
	recorder := &fakeRecorder{}
	service := newTestService(stores, recorder)
	actor := Actor{UserID: uuid.New(), TenantID: tenantID, Role: "chef"}

	export, err := service.Export(context.Background(), nil, actor, "req-1", patient.ID)
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	if export.Patient.FirstName != "Anna" || export.Patient.BirthDate != "1950-05-01" {
		t.Fatalf("patient = %+v", export.Patient)
	}
	if len(export.Visits) != 1 || export.Visits[0].PatientID != patient.ID {
		t.Fatalf("visits = %+v, want only the patient's visit", export.Visits)
	}
	if len(export.Reports) != 1 || export.Reports[0].ID != reportID {
		t.Fatalf("reports = %+v, want only the patient's report", export.Reports)
	}
	if len(export.Reports[0].Activities) != 1 || len(export.Reports[0].Transitions) != 1 {
		t.Fatalf("report details = %+v", export.Reports[0])
	}
	if len(export.AuditEvents) != 1 {
		t.Fatalf("audit events = %+v", export.AuditEvents)
	}

	if len(recorder.events) != 1 {
		t.Fatalf("recorded events = %+v, want one", recorder.events)
	}
	event := recorder.events[0]
	if event.Action != "patient.access_export" || event.EntityType != "patient" || event.EntityID != patient.ID ||
		event.ActorUserID != actor.UserID || event.RequestID != "req-1" {
		t.Fatalf("export event = %+v", event)
	}
	metadata, err := json.Marshal(event.Metadata)
	if err != nil {
		t.Fatalf("marshal metadata: %v", err)
	}
	if len(event.Metadata) != 1 || event.Metadata["patient_id"] != patient.ID.String() {
		t.Fatalf("metadata = %s, want patient_id only", metadata)
	}
	for _, text := range []string{"Anna", "Exportfrau", "1950", "Bericht", "Grund"} {
		if strings.Contains(string(metadata), text) {
			t.Fatalf("metadata contains %q: %s", text, metadata)
		}
	}
}

func TestExportTooLarge(t *testing.T) {
	tenantID := uuid.New()
	patient := testPatient(tenantID)
	stores := &fakeStores{patient: patient, visits: make([]visits.Visit, maxExportVisits+1)}
	recorder := &fakeRecorder{}
	service := newTestService(stores, recorder)

	_, err := service.Export(context.Background(), nil, Actor{UserID: uuid.New(), TenantID: tenantID, Role: "chef"}, "req", patient.ID)
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v, want ErrTooLarge", err)
	}
	if len(recorder.events) != 0 {
		t.Fatalf("audit events = %+v, want none", recorder.events)
	}
}
