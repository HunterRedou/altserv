package server

import "net/http"

// Handlers is the set of HTTP handlers the router wires together.
// It keeps the server package independent of the main package.
type Handlers struct {
	App            http.Handler
	Health         http.HandlerFunc
	Ready          http.HandlerFunc
	Metrics        http.HandlerFunc
	Reset          http.HandlerFunc
	Login          http.HandlerFunc
	LoginMFA       http.HandlerFunc
	Logout         http.HandlerFunc
	Me             http.HandlerFunc
	Users          http.HandlerFunc
	Create         http.HandlerFunc
	UserUpdateRole http.HandlerFunc
	AuditEvents    http.HandlerFunc
	Tenant         http.HandlerFunc

	MFAEnroll        http.HandlerFunc
	MFAConfirm       http.HandlerFunc
	MFADisable       http.HandlerFunc
	MFARecoveryCodes http.HandlerFunc

	PasswordResetRequest http.HandlerFunc
	PasswordResetConfirm http.HandlerFunc
	UserPasswordReset    http.HandlerFunc
	DisableUser          http.HandlerFunc
	EnableUser           http.HandlerFunc

	PatientCreate       http.HandlerFunc
	PatientList         http.HandlerFunc
	PatientGet          http.HandlerFunc
	PatientUpdate       http.HandlerFunc
	PatientAccessExport http.HandlerFunc

	AssignmentCreate        http.HandlerFunc
	AssignmentListByPatient http.HandlerFunc
	AssignmentList          http.HandlerFunc
	AssignmentRevoke        http.HandlerFunc

	CatalogList           http.HandlerFunc
	CatalogCreate         http.HandlerFunc
	CatalogGet            http.HandlerFunc
	DefinitionSearch      http.HandlerFunc
	DefinitionCreate      http.HandlerFunc
	DefinitionGet         http.HandlerFunc
	ContractList          http.HandlerFunc
	ContractGet           http.HandlerFunc
	ContractCreate        http.HandlerFunc
	ActivityCreate        http.HandlerFunc
	ActivityList          http.HandlerFunc
	ActivityListByPatient http.HandlerFunc
	ActivityGet           http.HandlerFunc
	ActivityRuleList      http.HandlerFunc
	ActivityRuleCreate    http.HandlerFunc

	TemplateCreate        http.HandlerFunc
	TemplateListByPatient http.HandlerFunc
	TemplateGet           http.HandlerFunc
	TemplateUpdate        http.HandlerFunc
	TemplateArchive       http.HandlerFunc

	VisitCreate        http.HandlerFunc
	VisitListByPatient http.HandlerFunc
	VisitGet           http.HandlerFunc
	VisitReschedule    http.HandlerFunc
	VisitStart         http.HandlerFunc
	VisitComplete      http.HandlerFunc
	VisitCancel        http.HandlerFunc
	VisitCorrect       http.HandlerFunc

	ReportCreate          http.HandlerFunc
	ReportListByVisit     http.HandlerFunc
	ReportListByPatient   http.HandlerFunc
	ReportGet             http.HandlerFunc
	ReportUpdate          http.HandlerFunc
	ReportSubmit          http.HandlerFunc
	ReportApprove         http.HandlerFunc
	ReportReturn          http.HandlerFunc
	ReportReadyForBilling http.HandlerFunc
	ReportTransitions     http.HandlerFunc

	BillingGenerate      http.HandlerFunc
	BillingGetActive     http.HandlerFunc
	BillingListByReport  http.HandlerFunc
	BillingRunGet        http.HandlerFunc
	BillingApprove       http.HandlerFunc
	BillingVoid          http.HandlerFunc
	BillingExportCSV     http.HandlerFunc
	BillingExportPDF     http.HandlerFunc
	BillingRuleList      http.HandlerFunc
	BillingRuleCreate    http.HandlerFunc
	BillingTransmission  http.HandlerFunc
	BillingTransmit      http.HandlerFunc
	BillingTransmissions http.HandlerFunc

	BreakGlassList    http.HandlerFunc
	BreakGlassRequest http.HandlerFunc
	BreakGlassApprove http.HandlerFunc
	BreakGlassDeny    http.HandlerFunc
	BreakGlassRevoke  http.HandlerFunc
	BreakGlassPatient http.HandlerFunc

	RetentionPolicyList    http.HandlerFunc
	RetentionPolicyCreate  http.HandlerFunc
	RetentionPolicyUpdate  http.HandlerFunc
	RetentionPolicyConfirm http.HandlerFunc
	RetentionPolicyDisable http.HandlerFunc
	RetentionReview        http.HandlerFunc

	LegalHoldList   http.HandlerFunc
	LegalHoldCreate http.HandlerFunc
	LegalHoldLift   http.HandlerFunc

	DeletionRequestList    http.HandlerFunc
	DeletionRequestCreate  http.HandlerFunc
	DeletionRequestApprove http.HandlerFunc
	DeletionRequestReject  http.HandlerFunc
	DeletionRequestCancel  http.HandlerFunc
	DeletionRequestExecute http.HandlerFunc
	DeletionRegisterList   http.HandlerFunc

	// BillingEnabled registers the billing routes. When it is false they do
	// not exist and answer 404, also for a chef.
	BillingEnabled bool

	Auth      func(http.Handler) http.Handler
	CSRF      func(http.Handler) http.Handler
	RequestID func(http.Handler) http.Handler
	Global    func(http.Handler) http.Handler
}

// NewRouter builds the route table. Public endpoints are registered directly;
// everything that needs a session runs Auth before CSRF so the CSRF middleware
// can compare the header with the token stored in the session.
func NewRouter(h Handlers) http.Handler {
	mux := http.NewServeMux()

	if h.App != nil {
		mux.Handle(RouteApp, h.App)
	}
	mux.HandleFunc(RouteHealth, h.Health)
	mux.HandleFunc(RouteReady, h.Ready)
	mux.HandleFunc(RouteMetrics, h.Metrics)
	mux.HandleFunc(RouteReset, h.Reset)
	mux.HandleFunc(RouteCreateTenant, h.Tenant)
	mux.HandleFunc(RouteLogin, h.Login)
	mux.HandleFunc(RouteLoginMFA, h.LoginMFA)
	mux.HandleFunc(RoutePasswordResetRequest, h.PasswordResetRequest)
	mux.HandleFunc(RoutePasswordResetConfirm, h.PasswordResetConfirm)

	protected := func(handler http.HandlerFunc) http.Handler {
		return h.Auth(h.CSRF(handler))
	}
	mux.Handle(RouteLogout, protected(h.Logout))
	mux.Handle(RouteMe, protected(h.Me))
	mux.Handle(RouteUsers, protected(h.Users))
	mux.Handle(RouteCreateUser, protected(h.Create))
	mux.Handle(RouteUpdateUserRole, protected(h.UserUpdateRole))
	mux.Handle(RouteAuditEvents, protected(h.AuditEvents))
	mux.Handle(RouteMFAEnroll, protected(h.MFAEnroll))
	mux.Handle(RouteMFAConfirm, protected(h.MFAConfirm))
	mux.Handle(RouteMFADisable, protected(h.MFADisable))
	mux.Handle(RouteMFARecoveryCodes, protected(h.MFARecoveryCodes))
	mux.Handle(RouteUserPasswordReset, protected(h.UserPasswordReset))
	mux.Handle(RouteDisableUser, protected(h.DisableUser))
	mux.Handle(RouteEnableUser, protected(h.EnableUser))
	mux.Handle(RoutePatients, protected(h.PatientList))
	mux.Handle(RouteCreatePatient, protected(h.PatientCreate))
	mux.Handle(RoutePatient, protected(h.PatientGet))
	mux.Handle(RouteUpdatePatient, protected(h.PatientUpdate))
	mux.Handle(RoutePatientAccessExport, protected(h.PatientAccessExport))
	mux.Handle(RoutePatientAssignments, protected(h.AssignmentListByPatient))
	mux.Handle(RouteCreateAssignment, protected(h.AssignmentCreate))
	mux.Handle(RouteAssignments, protected(h.AssignmentList))
	mux.Handle(RouteRevokeAssignment, protected(h.AssignmentRevoke))
	mux.Handle(RouteServiceCatalogs, protected(h.CatalogList))
	mux.Handle(RouteCreateServiceCatalog, protected(h.CatalogCreate))
	mux.Handle(RouteServiceCatalog, protected(h.CatalogGet))
	mux.Handle(RouteServiceDefinitions, protected(h.DefinitionSearch))
	mux.Handle(RouteCreateServiceDefinition, protected(h.DefinitionCreate))
	mux.Handle(RouteServiceDefinition, protected(h.DefinitionGet))
	mux.Handle(RouteServiceContracts, protected(h.ContractList))
	mux.Handle(RouteCreateServiceContract, protected(h.ContractCreate))
	mux.Handle(RouteServiceContract, protected(h.ContractGet))
	mux.Handle(RoutePatientActivities, protected(h.ActivityListByPatient))
	mux.Handle(RouteCreateActivity, protected(h.ActivityCreate))
	mux.Handle(RouteActivities, protected(h.ActivityList))
	mux.Handle(RouteActivity, protected(h.ActivityGet))
	mux.Handle(RouteActivityRules, protected(h.ActivityRuleList))
	mux.Handle(RouteCreateActivityRule, protected(h.ActivityRuleCreate))
	mux.Handle(RoutePatientTemplates, protected(h.TemplateListByPatient))
	mux.Handle(RouteCreateTemplate, protected(h.TemplateCreate))
	mux.Handle(RouteTemplate, protected(h.TemplateGet))
	mux.Handle(RouteUpdateTemplate, protected(h.TemplateUpdate))
	mux.Handle(RouteArchiveTemplate, protected(h.TemplateArchive))
	mux.Handle(RoutePatientVisits, protected(h.VisitListByPatient))
	mux.Handle(RouteCreateVisit, protected(h.VisitCreate))
	mux.Handle(RouteVisit, protected(h.VisitGet))
	mux.Handle(RouteRescheduleVisit, protected(h.VisitReschedule))
	mux.Handle(RouteStartVisit, protected(h.VisitStart))
	mux.Handle(RouteCompleteVisit, protected(h.VisitComplete))
	mux.Handle(RouteCancelVisit, protected(h.VisitCancel))
	mux.Handle(RouteCorrectVisit, protected(h.VisitCorrect))
	mux.Handle(RouteVisitReports, protected(h.ReportListByVisit))
	mux.Handle(RouteCreateReport, protected(h.ReportCreate))
	mux.Handle(RoutePatientReports, protected(h.ReportListByPatient))
	mux.Handle(RouteReport, protected(h.ReportGet))
	mux.Handle(RouteUpdateReport, protected(h.ReportUpdate))
	mux.Handle(RouteSubmitReport, protected(h.ReportSubmit))
	mux.Handle(RouteApproveReport, protected(h.ReportApprove))
	mux.Handle(RouteReturnReport, protected(h.ReportReturn))
	mux.Handle(RouteReadyForBillingReport, protected(h.ReportReadyForBilling))
	mux.Handle(RouteReportTransitions, protected(h.ReportTransitions))
	if h.BillingEnabled {
		mux.Handle(RouteReportBilling, protected(h.BillingGetActive))
		mux.Handle(RouteGenerateBilling, protected(h.BillingGenerate))
		mux.Handle(RouteReportBillingRuns, protected(h.BillingListByReport))
		mux.Handle(RouteBillingRun, protected(h.BillingRunGet))
		mux.Handle(RouteApproveBillingRun, protected(h.BillingApprove))
		mux.Handle(RouteVoidBillingRun, protected(h.BillingVoid))
		mux.Handle(RouteExportBillingCSV, protected(h.BillingExportCSV))
		mux.Handle(RouteExportBillingPDF, protected(h.BillingExportPDF))
		mux.Handle(RouteBillingRules, protected(h.BillingRuleList))
		mux.Handle(RouteCreateBillingRule, protected(h.BillingRuleCreate))
		mux.Handle(RouteBillingTransmit, protected(h.BillingTransmission))
		mux.Handle(RouteTransmitBillingRun, protected(h.BillingTransmit))
		mux.Handle(RouteBillingRunTransmissions, protected(h.BillingTransmissions))
	}
	mux.Handle(RouteBreakGlassGrants, protected(h.BreakGlassList))
	mux.Handle(RouteCreateBreakGlassGrant, protected(h.BreakGlassRequest))
	mux.Handle(RouteApproveBreakGlassGrant, protected(h.BreakGlassApprove))
	mux.Handle(RouteDenyBreakGlassGrant, protected(h.BreakGlassDeny))
	mux.Handle(RouteRevokeBreakGlassGrant, protected(h.BreakGlassRevoke))
	mux.Handle(RouteBreakGlassPatient, protected(h.BreakGlassPatient))
	mux.Handle(RouteRetentionPolicies, protected(h.RetentionPolicyList))
	mux.Handle(RouteCreateRetentionPolicy, protected(h.RetentionPolicyCreate))
	mux.Handle(RouteUpdateRetentionPolicy, protected(h.RetentionPolicyUpdate))
	mux.Handle(RouteConfirmRetentionPolicy, protected(h.RetentionPolicyConfirm))
	mux.Handle(RouteDisableRetentionPolicy, protected(h.RetentionPolicyDisable))
	mux.Handle(RouteRetentionReview, protected(h.RetentionReview))
	mux.Handle(RouteLegalHolds, protected(h.LegalHoldList))
	mux.Handle(RouteCreateLegalHold, protected(h.LegalHoldCreate))
	mux.Handle(RouteLiftLegalHold, protected(h.LegalHoldLift))
	mux.Handle(RouteDeletionRequests, protected(h.DeletionRequestList))
	mux.Handle(RouteCreateDeletionRequest, protected(h.DeletionRequestCreate))
	mux.Handle(RouteApproveDeletionRequest, protected(h.DeletionRequestApprove))
	mux.Handle(RouteRejectDeletionRequest, protected(h.DeletionRequestReject))
	mux.Handle(RouteCancelDeletionRequest, protected(h.DeletionRequestCancel))
	mux.Handle(RouteExecuteDeletionRequest, protected(h.DeletionRequestExecute))
	mux.Handle(RouteDeletionRegister, protected(h.DeletionRegisterList))

	var handler http.Handler = mux
	if h.Global != nil {
		handler = h.Global(handler)
	}
	if h.RequestID != nil {
		handler = h.RequestID(handler)
	}
	return handler
}
