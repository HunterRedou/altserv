package accessexport

import (
	"errors"
	"time"

	"github.com/HunterRedou/altserv/internal/audit"
	"github.com/HunterRedou/altserv/internal/reports"
	"github.com/HunterRedou/altserv/internal/visits"
	"github.com/google/uuid"
)

var (
	ErrForbidden = errors.New("forbidden")
	ErrNotFound  = errors.New("patient not found")
	// ErrTooLarge means one export cannot hold all rows of the patient. The
	// chef must use the manual procedure in docs/runbooks/data-subject-access.md.
	ErrTooLarge = errors.New("access export too large")
)

// Export is the Art. 15 GDPR copy for one patient. It is built inside the
// request and never stored.
type Export struct {
	GeneratedAt time.Time           `json:"generated_at"`
	Patient     Patient             `json:"patient"`
	Visits      []visits.Visit      `json:"visits"`
	Reports     []Report            `json:"reports"`
	AuditEvents []audit.EventRecord `json:"audit_events"`
}

// Patient is the decrypted master data of the patient.
type Patient struct {
	ID              uuid.UUID `json:"id"`
	TenantID        uuid.UUID `json:"tenant_id"`
	FirstName       string    `json:"first_name"`
	LastName        string    `json:"last_name"`
	BirthDate       string    `json:"birth_date"`
	Status          string    `json:"status"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
	StatusChangedAt time.Time `json:"status_changed_at"`
}

// Report is one report with its activities and its returns and corrections.
type Report struct {
	reports.Report
	Transitions []reports.ReportTransition `json:"transitions"`
}

// Actor is the authenticated user performing the export.
type Actor struct {
	UserID   uuid.UUID
	TenantID uuid.UUID
	Role     string
}
