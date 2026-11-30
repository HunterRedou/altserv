package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
)

type accessExportAPIResponse struct {
	Patient struct {
		ID        uuid.UUID `json:"id"`
		FirstName string    `json:"first_name"`
		LastName  string    `json:"last_name"`
		BirthDate string    `json:"birth_date"`
	} `json:"patient"`
	Visits []struct {
		ID        uuid.UUID `json:"id"`
		PatientID uuid.UUID `json:"patient_id"`
	} `json:"visits"`
	Reports []struct {
		ID          uuid.UUID `json:"id"`
		PatientID   uuid.UUID `json:"patient_id"`
		Note        string    `json:"note"`
		Activities  []any     `json:"activities"`
		Transitions []struct {
			Reason string `json:"reason"`
		} `json:"transitions"`
	} `json:"reports"`
	AuditEvents []struct {
		Action     string     `json:"action"`
		EntityType string     `json:"entity_type"`
		EntityID   *uuid.UUID `json:"entity_id"`
	} `json:"audit_events"`
}

// TestAccessExportHTTPFlow covers WP-19: only a chef of the patient's tenant
// can export, the export holds the patient's visits, reports and audit events
// and nothing of another patient, and the export audit event holds ids only.
func TestAccessExportHTTPFlow(t *testing.T) {
	dbURL := os.Getenv("TEST_DB_URL")
	if dbURL == "" {
		t.Skip("TEST_DB_URL not set; skipping database integration test")
	}

	conn, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer conn.Close()

	if err := conn.Ping(); err != nil {
		t.Skipf("database not reachable: %v", err)
	}

	handler, queries, tx := newSessionTestAPI(t, conn)
	defer tx.Rollback()

	tenant := createTenant(t, queries, "valid")
	chef := createUserWithPassword(t, queries, tenant.ID, "chef@a.de", "secret", "chef")
	employee := createUserWithPassword(t, queries, tenant.ID, "employee@a.de", "secret", "employee")
	admin := createUserWithPassword(t, queries, tenant.ID, "admin@a.de", "secret", "platform_admin")
	otherTenant := createTenant(t, queries, "valid")
	otherChef := createUserWithPassword(t, queries, otherTenant.ID, "chef@b.de", "secret", "chef")

	chefLogin := loginAs(t, handler, chef.Email, "secret")
	employeeLogin := loginAs(t, handler, employee.Email, "secret")
	adminLogin := loginAs(t, handler, admin.Email, "secret")
	otherChefLogin := loginAs(t, handler, otherChef.Email, "secret")

	patientID := createPatientViaAPI(t, handler, chefLogin, "Anna", "Exportfrau")
	otherPatientID := createPatientViaAPI(t, handler, chefLogin, "Bernd", "Fremdmann")

	assignBody := fmt.Sprintf(`{"employee_id":%q,"assignment_type":"regular"}`, employee.ID.String())
	for _, id := range []uuid.UUID{patientID, otherPatientID} {
		if rec := doRequest(handler, http.MethodPost, "/api/patients/"+id.String()+"/assignments", assignBody, chefLogin.cookie, chefLogin.csrf); rec.Code != http.StatusCreated {
			t.Fatalf("assign employee status = %d, body = %s", rec.Code, rec.Body.String())
		}
	}

	visitID, reportID := createReportedVisit(t, handler, chefLogin, employeeLogin, employee.ID, patientID, "Bericht Anna")
	otherVisitID, otherReportID := createReportedVisit(t, handler, chefLogin, employeeLogin, employee.ID, otherPatientID, "Bericht Bernd")

	// The chef returns the report so the export holds a decrypted reason.
	returnBody := `{"version":3,"reason":"Bitte ergaenzen"}`
	if rec := doRequest(handler, http.MethodPost, "/api/reports/"+reportID.String()+"/approve", `{"version":2}`, chefLogin.cookie, chefLogin.csrf); rec.Code != http.StatusOK {
		t.Fatalf("approve report status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if rec := doRequest(handler, http.MethodPost, "/api/reports/"+reportID.String()+"/return", returnBody, chefLogin.cookie, chefLogin.csrf); rec.Code != http.StatusOK {
		t.Fatalf("return report status = %d, body = %s", rec.Code, rec.Body.String())
	}

	exportPath := "/api/patients/" + patientID.String() + "/access-export"

	t.Run("employee and platform_admin get 403", func(t *testing.T) {
		for name, login := range map[string]loginResult{"employee": employeeLogin, "platform_admin": adminLogin} {
			if rec := doRequest(handler, http.MethodGet, exportPath, "", login.cookie, ""); rec.Code != http.StatusForbidden {
				t.Fatalf("%s export status = %d, want 403, body = %s", name, rec.Code, rec.Body.String())
			}
		}
	})

	t.Run("chef of another tenant gets 404", func(t *testing.T) {
		if rec := doRequest(handler, http.MethodGet, exportPath, "", otherChefLogin.cookie, ""); rec.Code != http.StatusNotFound {
			t.Fatalf("other tenant chef export status = %d, want 404, body = %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("chef gets only this patient's data", func(t *testing.T) {
		rec := doRequest(handler, http.MethodGet, exportPath, "", chefLogin.cookie, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("chef export status = %d, body = %s", rec.Code, rec.Body.String())
		}
		raw := rec.Body.String()
		var export accessExportAPIResponse
		decodeJSON(t, rec, &export)

		if export.Patient.ID != patientID || export.Patient.FirstName != "Anna" || export.Patient.LastName != "Exportfrau" || export.Patient.BirthDate != "1950-05-01" {
			t.Fatalf("export patient = %+v", export.Patient)
		}
		if len(export.Visits) != 1 || export.Visits[0].ID != visitID {
			t.Fatalf("export visits = %+v", export.Visits)
		}
		if len(export.Reports) != 1 || export.Reports[0].ID != reportID || export.Reports[0].Note != "Bericht Anna" {
			t.Fatalf("export reports = %+v", export.Reports)
		}
		if len(export.Reports[0].Activities) != 1 {
			t.Fatalf("export report activities = %+v", export.Reports[0].Activities)
		}
		if len(export.Reports[0].Transitions) != 1 || export.Reports[0].Transitions[0].Reason != "Bitte ergaenzen" {
			t.Fatalf("export report transitions = %+v", export.Reports[0].Transitions)
		}

		actions := map[string]bool{}
		for _, event := range export.AuditEvents {
			actions[event.Action] = true
			if event.EntityID != nil && (*event.EntityID == otherPatientID || *event.EntityID == otherVisitID || *event.EntityID == otherReportID) {
				t.Fatalf("export contains an audit event of another patient: %+v", event)
			}
		}
		for _, want := range []string{"patient.created", "visit.created", "report.created", "report.returned", "assignment.created"} {
			if !actions[want] {
				t.Errorf("export audit events miss %q; got %v", want, actions)
			}
		}

		for _, forbidden := range []string{otherPatientID.String(), otherVisitID.String(), otherReportID.String(), "Bernd", "Fremdmann", "Bericht Bernd"} {
			if strings.Contains(raw, forbidden) {
				t.Fatalf("export contains data of another patient: %q", forbidden)
			}
		}
	})

	t.Run("export audit event holds ids only", func(t *testing.T) {
		var metadata []byte
		var actorID uuid.UUID
		err := tx.QueryRow(`
			SELECT actor_user_id, metadata FROM audit_events
			WHERE tenant_id = $1 AND action = 'patient.access_export' AND entity_id = $2`,
			tenant.ID, patientID).Scan(&actorID, &metadata)
		if err != nil {
			t.Fatalf("load export audit event: %v", err)
		}
		if actorID != chef.ID {
			t.Fatalf("export audit actor = %s, want %s", actorID, chef.ID)
		}
		var decoded map[string]any
		if err := json.Unmarshal(metadata, &decoded); err != nil {
			t.Fatalf("decode metadata: %v", err)
		}
		if len(decoded) != 1 || decoded["patient_id"] != patientID.String() {
			t.Fatalf("export audit metadata = %s, want patient_id only", metadata)
		}
		for _, name := range []string{"Anna", "Exportfrau", "1950"} {
			if strings.Contains(string(metadata), name) {
				t.Fatalf("export audit metadata contains %q: %s", name, metadata)
			}
		}
	})
}

// createReportedVisit plans, performs and reports one visit for a patient. The
// report is submitted so the chef can approve and return it.
func createReportedVisit(t *testing.T, handler http.Handler, chefLogin, employeeLogin loginResult, employeeID, patientID uuid.UUID, note string) (uuid.UUID, uuid.UUID) {
	t.Helper()

	planned := time.Now().Add(-2 * time.Hour).UTC().Truncate(time.Second)
	body := fmt.Sprintf(`{"employee_id":%q,"planned_start":%q}`, employeeID.String(), planned.Format(time.RFC3339))
	rec := doRequest(handler, http.MethodPost, "/api/patients/"+patientID.String()+"/visits", body, chefLogin.cookie, chefLogin.csrf)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create visit status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var visit visitAPIResponse
	decodeJSON(t, rec, &visit)
	visitPath := "/api/visits/" + visit.ID.String()
	for _, step := range []string{"/start", "/complete"} {
		if rec := doRequest(handler, http.MethodPost, visitPath+step, "", employeeLogin.cookie, employeeLogin.csrf); rec.Code != http.StatusOK {
			t.Fatalf("visit %s status = %d, body = %s", step, rec.Code, rec.Body.String())
		}
	}

	activityBody := fmt.Sprintf(`{"performed_at":%q,"duration_minutes":30,"note":"Grundpflege"}`, time.Now().Add(-30*time.Minute).UTC().Format(time.RFC3339))
	rec = doRequest(handler, http.MethodPost, "/api/patients/"+patientID.String()+"/activities", activityBody, employeeLogin.cookie, employeeLogin.csrf)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create activity status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var activity activityAPIResponse
	decodeJSON(t, rec, &activity)

	reportBody := fmt.Sprintf(`{"note":%q,"activities":[{"activity_id":%q,"quantity":1}]}`, note, activity.ID.String())
	rec = doRequest(handler, http.MethodPost, visitPath+"/reports", reportBody, employeeLogin.cookie, employeeLogin.csrf)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create report status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var report reportAPIResponse
	decodeJSON(t, rec, &report)
	if rec := doRequest(handler, http.MethodPost, "/api/reports/"+report.ID.String()+"/submit", `{"version":1}`, employeeLogin.cookie, employeeLogin.csrf); rec.Code != http.StatusOK {
		t.Fatalf("submit report status = %d, body = %s", rec.Code, rec.Body.String())
	}
	return visit.ID, report.ID
}
