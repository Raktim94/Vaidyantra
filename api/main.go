package main

import (
	"context"
	_ "embed"
	"log"
	"net/http"
	"os"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed schema.sql
var baseSchema string

//go:embed scheduling_schema.sql
var schedulingSchema string

//go:embed queue_schema.sql
var queueSchema string

//go:embed cancellation_schema.sql
var cancellationSchema string

//go:embed message_schema.sql
var messageSchema string

//go:embed identity_schema.sql
var identitySchema string

//go:embed proxy_schema.sql
var proxySchema string

//go:embed task_schema.sql
var taskSchema string

//go:embed steward_schema.sql
var stewardSchema string

//go:embed absence_schema.sql
var absenceSchema string

//go:embed inventory_schema.sql
var inventorySchema string

//go:embed stock_safety_schema.sql
var stockSafetySchema string

//go:embed stock_writeoff_schema.sql
var stockWriteoffSchema string

//go:embed visit_note_schema.sql
var visitNoteSchema string

//go:embed catalogue_import_schema.sql
var catalogueImportSchema string

//go:embed contact_schema.sql
var contactSchema string

//go:embed accounts_schema.sql
var accountsSchema string

//go:embed lab_schema.sql
var labSchema string

//go:embed pharmacy_schema.sql
var pharmacySchema string

//go:embed facility_schema.sql
var facilitySchema string

//go:embed assignment_schema.sql
var assignmentSchema string

//go:embed lab_recollection_schema.sql
var labRecollectionSchema string

//go:embed customer_schema.sql
var customerSchema string

//go:embed waitlist_schema.sql
var waitlistSchema string

//go:embed wristband_schema.sql
var wristbandSchema string

//go:embed attachments_schema.sql
var attachmentsSchema string

//go:embed bed_schema.sql
var bedSchema string

//go:embed sendout_schema.sql
var sendoutSchema string

//go:embed incident_schema.sql
var incidentSchema string

//go:embed incident_waste_schema.sql
var incidentWasteSchema string

//go:embed nursing_obs_schema.sql
var nursingObsSchema string

//go:embed audit_actions_schema.sql
var auditActionsSchema string

//go:embed procurement_schema.sql
var procurementSchema string

//go:embed equipment_schema.sql
var equipmentSchema string

//go:embed service_request_schema.sql
var serviceRequestSchema string

//go:embed emergency_schema.sql
var emergencySchema string

var schema = baseSchema + "\n" + schedulingSchema + "\n" + queueSchema + "\n" + cancellationSchema + "\n" + messageSchema + "\n" + identitySchema + "\n" + proxySchema + "\n" + taskSchema + "\n" + stewardSchema + "\n" + absenceSchema + "\n" + contactSchema + "\n" + inventorySchema + "\n" + stockSafetySchema + "\n" + stockWriteoffSchema + "\n" + catalogueImportSchema + "\n" + accountsSchema + "\n" + facilitySchema + "\n" + labSchema + "\n" + visitNoteSchema + "\n" + pharmacySchema + "\n" + assignmentSchema + "\n" + labRecollectionSchema + "\n" + customerSchema + "\n" + waitlistSchema + "\n" + wristbandSchema + "\n" + bedSchema + "\n" + attachmentsSchema + "\n" + serviceRequestSchema + "\n" + procurementSchema + "\n" + incidentSchema + "\n" + incidentWasteSchema + "\n" + nursingObsSchema + "\n" + emergencySchema + "\n" + sendoutSchema + "\n" + equipmentSchema + "\n" + auditActionsSchema

type app struct {
	db          *pgxpool.Pool
	zone        *time.Location
	staffAccess bool
	demoSignIn  bool
	// real is a production installation: first-run setup, password accounts, no demo data.
	real  bool
	setup *setupGate
}

func main() {
	if os.Getenv("DATABASE_URL") == "" {
		log.Fatal("Set DATABASE_URL to the PostgreSQL database")
	}
	demo := os.Getenv("FRONT_DESK_DEMO") == "1"
	mode := os.Getenv("FRONT_DESK_ACCESS_MODE")
	if mode != "" && mode != "demo" && mode != "staff" {
		log.Fatal("FRONT_DESK_ACCESS_MODE must be demo or staff")
	}
	if !demo && mode == "demo" {
		log.Fatal("FRONT_DESK_ACCESS_MODE=demo needs FRONT_DESK_DEMO=1")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(ctx, schema); err != nil {
		log.Fatal(err)
	}
	zone, err := time.LoadLocation(syntheticFacilityZone)
	if err != nil {
		log.Fatal(err)
	}
	a := app{db: db, zone: zone, staffAccess: mode == "staff" || !demo, demoSignIn: demo && os.Getenv("FRONT_DESK_DEMO_STAFF_LOGIN") == "1", real: !demo, setup: &setupGate{}}
	workerContext, stopWorker := context.WithCancel(context.Background())
	defer stopWorker()
	go a.runTaskInboxWorker(workerContext)
	if a.demoSignIn {
		if !a.staffAccess {
			log.Fatal("FRONT_DESK_DEMO_STAFF_LOGIN=1 requires FRONT_DESK_ACCESS_MODE=staff")
		}
		if err := seedDemoStaff(ctx, a); err != nil {
			log.Fatal(err)
		}
		if err := seedDemoFacility(ctx, a); err != nil {
			log.Fatal(err)
		}
		log.Print("Synthetic demo staff sign-in is enabled. It does not verify identity; never use it with real data.")
	}
	if a.real {
		done, _, err := a.setupDone(ctx)
		if err != nil {
			log.Fatal(err)
		}
		if !done {
			if a.setup.token, err = loadSetupToken(); err != nil {
				log.Fatal(err)
			}
			log.Printf("FIRST-RUN SETUP: open the app in a browser and enter this setup token: %s", a.setup.token)
		} else {
			clearSetupTokenFile()
		}
	}
	mux := a.routes()
	if root := os.Getenv("FRONT_DESK_WEB_DIR"); root != "" {
		mux.Handle("/", staticFiles(root))
	}
	listen := os.Getenv("FRONT_DESK_LISTEN")
	if listen == "" {
		listen = "127.0.0.1:8080"
	}
	var handler http.Handler = openBoundary(mux)
	if demo {
		handler = demoBoundary(mux)
		if len(publicHosts) > 0 {
			log.Print("Public hosts enabled. The demo sign-in does not verify identity; serve synthetic data only.")
		}
	}
	srv := &http.Server{Addr: listen, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second}
	if demo {
		log.Printf("Front desk demo listening on %s", listen)
	} else {
		log.Printf("Vaidyantra listening on %s", listen)
	}
	log.Fatal(srv.ListenAndServe())
}

func (a app) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := a.db.Ping(r.Context()); err != nil {
			problem(w, 503, "Database unavailable.")
			return
		}
		respond(w, 200, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/demo-instance", a.requireStaff(receptionRead, a.demoInstance))
	mux.HandleFunc("GET /api/setup/status", a.setupStatus)
	mux.HandleFunc("GET /api/public/facility", a.publicFacility)
	mux.HandleFunc("GET /api/dashboard", a.requireStaff(receptionRead, a.dashboard))
	mux.HandleFunc("GET /api/departments", a.requireStaff(receptionRead, a.activeDepartments))
	mux.HandleFunc("GET /api/operations/departments", a.requireStaff(operationsRead, a.departmentDashboard))
	mux.HandleFunc("GET /api/operations/recorded-arrivals", a.requireStaff(operationsRead, a.recordedArrivals))
	mux.HandleFunc("GET /api/patients/{id}/attachments", a.attachmentAuth(receptionRead, a.listAttachments))
	mux.HandleFunc("POST /api/patients/{id}/attachments", a.attachmentAuth(receptionWrite, a.uploadAttachment))
	mux.HandleFunc("GET /api/attachments/{id}/download", a.attachmentAuth(receptionRead, a.downloadAttachment))
	mux.HandleFunc("POST /api/attachments/{id}/grants", a.attachmentAuth(receptionWrite, a.createAttachmentGrant))
	mux.HandleFunc("POST /api/attachments/{id}/revoke", a.attachmentAuth(receptionWrite, a.revokeAttachment))
	mux.HandleFunc("POST /api/attachment-grants/{id}/revoke", a.attachmentAuth(receptionWrite, a.revokeAttachmentGrant))
	mux.HandleFunc("GET /api/patients", a.requireStaff(receptionRead, a.patients))
	mux.HandleFunc("POST /api/ai/intake-assist", a.requireStaff(receptionRead, a.intakeAssist))
	mux.HandleFunc("POST /api/ai/daily-briefing", a.requireStaff(receptionRead, a.dailyBriefing))
	mux.HandleFunc("POST /api/patients/search", a.requireStaff(receptionRead, a.searchPatients))
	mux.HandleFunc("GET /api/staff/session", a.currentStaff)
	mux.HandleFunc("POST /api/patients", a.requireStaff(receptionWrite, a.register))
	mux.HandleFunc("GET /api/appointments", a.requireStaff(nursingHandoffs, a.queue))
	mux.HandleFunc("GET /api/facility-clock", a.requireStaff(facilityClockRead, a.facilityClock))
	mux.HandleFunc("GET /api/scheduling-policy", a.requireStaff(scheduleRead, a.scheduling))
	mux.HandleFunc("GET /api/availability", a.requireStaff(receptionRead, a.availability))
	mux.HandleFunc("GET /api/appointments/{id}/events", a.requireStaff(visitProgress, a.history))
	mux.HandleFunc("POST /api/holds", a.requireStaff(receptionWrite, a.hold))
	mux.HandleFunc("POST /api/holds/confirm", a.requireStaff(receptionWrite, a.confirmHold))
	mux.HandleFunc("POST /api/appointments", a.requireStaff(receptionWrite, a.book))
	mux.HandleFunc("PATCH /api/appointments/{id}", a.requireStaff(receptionWrite, a.transition))
	mux.HandleFunc("GET /api/pharmacy/catalogue", a.requirePharmacyStaff(pharmacyRead, a.pharmacyCatalogue))
	mux.HandleFunc("GET /api/lab/departments", a.requireLabStaff(labRead, a.labDepartments))
	mux.HandleFunc("GET /api/lab/catalogue", a.requireLabStaff(labRead, a.labCatalogue))
	mux.HandleFunc("GET /api/lab/sendouts", a.requireLabStaff(sendoutRead, a.listSendouts))
	mux.HandleFunc("POST /api/lab/sendouts", a.requireLabStaff(sendoutWrite, a.createSendout))
	mux.HandleFunc("POST /api/lab/sendouts/{id}/dispatch", a.requireLabStaff(sendoutWrite, a.changeSendout("pending_dispatch", "dispatched", "sendout.dispatch")))
	mux.HandleFunc("POST /api/lab/sendouts/{id}/receive", a.requireLabStaff(sendoutWrite, a.changeSendout("dispatched", "result_received", "sendout.receive")))
	mux.HandleFunc("POST /api/lab/critical-acks/{id}/acknowledge", a.requireLabStaff(criticalAcknowledge, a.acknowledgeCriticalResult))
	mux.HandleFunc("GET /api/lab/orders", a.requireLabStaff(labRead, a.listLabOrders))
	mux.HandleFunc("POST /api/appointments/{id}/lab-orders", a.requireLabStaff(labOrder, a.createLabOrder))
	mux.HandleFunc("POST /api/lab/orders/{id}/recollection", a.requireLabStaff(labResult, a.labRecollection))
	mux.HandleFunc("POST /api/lab/orders/{id}/actions", a.requireLabStaff(labResult, a.updateLabOrder))
	mux.HandleFunc("GET /api/appointments/{id}/visit-history", a.requireClinicalStaff(clinicalRead, a.getVisitHistory))
	mux.HandleFunc("GET /api/appointments/{id}/prior-lab-results", a.requireClinicalStaff(clinicalRead, a.getPriorLabResults))
	mux.HandleFunc("GET /api/appointments/{id}/visit-note", a.requireClinicalStaff(clinicalRead, a.getVisitNote))
	mux.HandleFunc("POST /api/appointments/{id}/visit-note", a.requireClinicalStaff(clinicalWrite, a.signVisitNote))
	mux.HandleFunc("POST /api/inventory/catalogue-imports", a.requireStaff(inventoryWrite, a.importCatalogue))
	mux.HandleFunc("GET /api/inventory/catalogue-imports", a.requireStaff(inventoryRead, a.listCatalogueImports))
	if a.staffAccess {
		mux.HandleFunc("GET /api/procurement/requests", a.requireStaff(inventoryRead, a.listPurchaseRequests))
		mux.HandleFunc("POST /api/procurement/requests", a.requireStaff(inventoryWrite, a.createPurchaseRequest))
		mux.HandleFunc("POST /api/procurement/requests/{id}/{action}", a.requireStaff(inventoryWrite, a.transitionPurchaseRequest))
		mux.HandleFunc("POST /api/inventory/items", a.requireStaff(inventoryWrite, a.createInventoryItem))
		mux.HandleFunc("GET /api/inventory/items", a.requireStaff(inventoryRead, a.listInventoryItems))
		mux.HandleFunc("POST /api/inventory/receipts", a.requireStaff(inventoryWrite, a.createInventoryReceipt))
		mux.HandleFunc("GET /api/inventory/receipts", a.requireStaff(inventoryRead, a.listInventoryReceipts))
		mux.HandleFunc("POST /api/inventory/approvals", a.requireStaff(inventoryWrite, a.approveInventoryItem))
		mux.HandleFunc("POST /api/inventory/inspections", a.requireStaff(inventoryWrite, a.inspectInventoryReceipt))
		mux.HandleFunc("GET /api/inventory/worklist", a.requireStaff(inventoryRead, a.listInventoryWorklist))
		mux.HandleFunc("POST /api/inventory/dispatches", a.requireStaff(inventoryWrite, a.dispatchInventory))
		mux.HandleFunc("POST /api/inventory/transfer-receipts", a.requireStaff(inventoryWrite, a.receiveInventoryTransfer))
		mux.HandleFunc("POST /api/inventory/discrepancy-events", a.requireStaff(inventoryWrite, a.recordInventoryDiscrepancyEvent))
		mux.HandleFunc("GET /api/inventory/discrepancies", a.requireStaff(inventoryRead, a.listInventoryDiscrepancies))
		mux.HandleFunc("GET /api/inventory/stock", a.requireStaff(inventoryRead, a.listInventoryStock))
		mux.HandleFunc("GET /api/inventory/writeoffs", a.requireStaff(stockWriteoff, a.pendingWriteoffs))
		mux.HandleFunc("POST /api/inventory/writeoffs", a.requireStaff(stockWriteoff, a.requestWriteoff))
		mux.HandleFunc("POST /api/inventory/writeoffs/{id}/approve", a.requireStaff(stockWriteoff, a.approveWriteoff))
		mux.HandleFunc("POST /api/inventory/quarantine-events", a.requireStaff(inventoryWrite, a.recordBatchQuarantine))
		mux.HandleFunc("GET /api/inventory/expiring", a.requireStaff(inventoryRead, a.listExpiringInventory))
		mux.HandleFunc("GET /api/inventory/transfers", a.requireStaff(inventoryRead, a.listInventoryTransfers))
		mux.HandleFunc("POST /api/patients/{id}/birth-date", a.requireStaff(receptionWrite, a.amendBirthDate))
		mux.HandleFunc("POST /api/patients/{id}/contacts", a.requireStaff(receptionWrite, a.addPatientContact))
		mux.HandleFunc("GET /api/patients/{id}/contacts", a.requireStaff(receptionRead, a.patientContacts))
		mux.HandleFunc("POST /api/patients/{id}/contacts/{contactId}/retire", a.requireStaff(receptionWrite, a.retireContact))
		mux.HandleFunc("GET /api/contacts/lookup", a.requireStaff(receptionRead, a.lookupByPhone))
		mux.HandleFunc("POST /api/patients/{id}/registration-review", a.requireStaff(identityResolve, a.reviewRegistration))
		mux.HandleFunc("POST /api/patients/{id}/reconcile", a.requireStaff(identityResolve, a.reconcilePatient))
		mux.HandleFunc("GET /api/patients/{id}/reconciliation-preview", a.requireStaff(identityResolve, a.reconciliationPreview))
		mux.HandleFunc("GET /api/patients/{id}/reconciliation", a.requireStaff(receptionRead, a.patientReconciliation))
		mux.HandleFunc("POST /api/patients/{id}/proxy-grants", a.requireStaff(receptionWrite, a.createProxyGrant))
		mux.HandleFunc("GET /api/patients/{id}/proxy-grants", a.requireStaff(receptionRead, a.proxyGrants))
		mux.HandleFunc("POST /api/proxy-grants/{id}/actions", a.requireStaff(receptionWrite, a.changeProxyGrant))
		mux.HandleFunc("GET /api/proxy-grants/{id}/events", a.requireStaff(receptionRead, a.proxyGrantEvents))
		mux.HandleFunc("POST /api/proxy-grants/{id}/access-tokens", a.requireStaff(receptionWrite, a.issueProxyToken))
		mux.HandleFunc("POST /api/appointments/{id}/sensitivity", a.requireStaff(receptionWrite, a.setAppointmentSensitivity))
		mux.HandleFunc("GET /api/proxy-access/appointments", a.proxyAppointments)
		mux.HandleFunc("GET /api/proxy-access/appointments/{id}/events", a.proxyAppointmentEvents)
		mux.HandleFunc("GET /api/task-due-policies", a.requireStaff(scheduleRead, a.listTaskDuePolicies))
		mux.HandleFunc("POST /api/task-due-policies", a.requireStaff(schedulePublish, a.publishTaskDuePolicy))
		mux.HandleFunc("GET /api/nursing/observations", a.requireStaff(nursingObsRead, a.listNursingObs))
		mux.HandleFunc("POST /api/nursing/observations", a.requireStaff(nursingObsWrite, a.createNursingObs))
		mux.HandleFunc("GET /api/nursing/handoffs", a.requireStaff(nursingObsRead, a.listNursingShiftHandoffs))
		mux.HandleFunc("POST /api/nursing/handoffs", a.requireStaff(nursingObsWrite, a.createNursingShiftHandoff))
		mux.HandleFunc("POST /api/nursing/handoffs/{id}/ack", a.requireStaff(nursingObsWrite, a.ackNursingShiftHandoff))
		mux.HandleFunc("GET /api/emergency/intervals", a.requireStaff(intervalRead, a.getEmergencyIntervals))
		mux.HandleFunc("PUT /api/emergency/intervals", a.requireStaff(staffManage, a.setEmergencyIntervals))
		mux.HandleFunc("GET /api/emergency", a.requireStaff(emergencyWork, a.listEmergency))
		mux.HandleFunc("POST /api/emergency", a.requireStaff(emergencyWork, a.createEmergency))
		mux.HandleFunc("POST /api/emergency/{id}/actions", a.requireStaff(emergencyWork, a.changeEmergency))

		mux.HandleFunc("GET /api/incidents", a.requireStaff(incidentWork, a.listIncidents))
		mux.HandleFunc("POST /api/incidents", a.requireStaff(incidentWork, a.createIncident))
		mux.HandleFunc("POST /api/incidents/{id}/actions", a.requireStaff(incidentWork, a.changeIncident))
		mux.HandleFunc("GET /api/equipment", a.requireStaff(equipmentRead, a.listEquipment))
		mux.HandleFunc("POST /api/equipment", a.requireStaff(equipmentManage, a.createEquipment))
		mux.HandleFunc("POST /api/equipment/{id}/actions", a.requireStaff(equipmentCheck, a.changeEquipment))
		mux.HandleFunc("POST /api/utility-outages", a.requireStaff(equipmentCheck, a.reportOutage))
		mux.HandleFunc("POST /api/utility-outages/{id}/resolve", a.requireStaff(equipmentManage, a.resolveOutage))
		mux.HandleFunc("GET /api/service-requests", a.requireStaff(serviceWork, a.listServiceRequests))
		mux.HandleFunc("POST /api/service-requests", a.requireStaff(serviceWork, a.createServiceRequest))
		mux.HandleFunc("POST /api/service-requests/{id}/actions", a.requireStaff(serviceWork, a.changeServiceRequest))
		mux.HandleFunc("POST /api/tasks", a.requireStaff(receptionWrite, a.createTask))
		mux.HandleFunc("GET /api/tasks", a.requireStaff(receptionRead, a.listTasks))
		mux.HandleFunc("POST /api/tasks/{id}/actions", a.requireStaff(receptionWrite, a.changeTask))
		mux.HandleFunc("GET /api/tasks/{id}/events", a.requireStaff(receptionRead, a.taskEvents))
		mux.HandleFunc("GET /api/tasks/{id}/evidence", a.requireStaff(receptionRead, a.listTaskEvidence))
		mux.HandleFunc("POST /api/tasks/{id}/evidence", a.requireStaff(receptionWrite, a.addTaskEvidence))
		mux.HandleFunc("GET /api/tasks/{id}/evidence/{evidenceId}", a.requireStaff(receptionRead, a.downloadTaskEvidence))
		mux.HandleFunc("GET /api/tasks/{id}/notifications", a.requireStaff(receptionRead, a.taskNotifications))
		mux.HandleFunc("GET /api/task-notifications", a.requireStaff(receptionRead, a.myNotifications))
		mux.HandleFunc("GET /api/task-notification-review", a.requireStaff(receptionRead, a.notificationReview))
		mux.HandleFunc("POST /api/task-notifications/{id}/attempts", a.requireStaff(receptionWrite, a.recordNotificationAttempt))
		mux.HandleFunc("POST /api/task-notifications/{id}/acknowledge", a.requireStaff(receptionWrite, a.acknowledgeNotification))
		mux.HandleFunc("POST /api/task-notifications/{id}/requeue", a.requireStaff(receptionWrite, a.requeueNotification))
		mux.HandleFunc("GET /api/patients/{id}/amendments", a.requireStaff(receptionRead, a.patientAmendments))
		mux.HandleFunc("POST /api/message-templates", a.requireStaff(schedulePublish, a.publishMessageTemplate))
		mux.HandleFunc("GET /api/message-templates", a.requireStaff(scheduleRead, a.messageTemplates))
		mux.HandleFunc("POST /api/appointments/{id}/message-drafts", a.requireStaff(receptionWrite, a.createMessageDraft))
		mux.HandleFunc("GET /api/appointments/{id}/message-drafts", a.requireStaff(receptionRead, a.messageDrafts))
		mux.HandleFunc("POST /api/appointments/{id}/cancellation-reviews", a.requireStaff(receptionWrite, a.openCancellationReview))
		mux.HandleFunc("POST /api/cancellation-reviews/{id}/actions", a.requireStaff(receptionWrite, a.changeCancellationReview))
		mux.HandleFunc("GET /api/cancellation-reviews", a.requireStaff(receptionRead, a.cancellationWorklist))
		mux.HandleFunc("GET /api/scheduling/cancellation-summary", a.requireStaff(scheduleRead, a.cancellationSummary))
		mux.HandleFunc("GET /api/cancellation-reviews/{id}/events", a.requireStaff(receptionRead, a.cancellationHistory))
		mux.HandleFunc("GET /api/cancellation-review-policy", a.requireStaff(scheduleRead, a.cancellationPolicy))
		mux.HandleFunc("POST /api/cancellation-review-policy", a.requireStaff(schedulePublish, a.publishCancellationPolicy))
		mux.HandleFunc("GET /api/queue-policy", a.requireStaff(scheduleRead, a.queuePolicy))
		mux.HandleFunc("POST /api/queue-policy", a.requireStaff(schedulePublish, a.publishQueuePolicy))
		mux.HandleFunc("POST /api/appointments/{id}/queue", a.requireStaff(receptionWrite, a.admitOutpatient))
		mux.HandleFunc("GET /api/public-queue", a.publicOutpatientQueue)
		mux.HandleFunc("GET /api/outpatient-queue", a.requireStaff(visitProgress, a.outpatientQueue))
		mux.HandleFunc("POST /api/provider-absences", a.requireStaff(schedulePublish, a.declareAbsence))
		mux.HandleFunc("POST /api/provider-absences/{id}/resolution", a.requireStaff(schedulePublish, a.resolveAbsence))
		mux.HandleFunc("GET /api/provider-absences", a.requireStaff(scheduleRead, a.providerAbsences))
		mux.HandleFunc("GET /api/appointments/delays", a.requireStaff(receptionRead, a.pendingDelays))
		mux.HandleFunc("POST /api/appointments/{id}/delays", a.requireStaff(receptionWrite, a.recordDelay))
		mux.HandleFunc("GET /api/appointments/notice-retries", a.requireStaff(receptionRead, a.pendingNotices))
		mux.HandleFunc("POST /api/appointments/{id}/notice-attempts", a.requireStaff(receptionWrite, a.recordNoticeAttempt))
		mux.HandleFunc("GET /api/scheduling-providers", a.requireStaff(scheduleRead, a.schedulingProviders))
		mux.HandleFunc("GET /api/appointments/affected", a.requireStaff(receptionRead, a.affectedAppointments))
		mux.HandleFunc("POST /api/appointments/{id}/reschedule", a.requireStaff(receptionWrite, a.reschedule))
		mux.HandleFunc("POST /api/appointments/{id}/wristbands", a.requireStaff(receptionWrite, a.issueWristband))
		mux.HandleFunc("GET /api/appointments/{id}/wristbands", a.requireStaff(receptionRead, a.visitWristbands))
		mux.HandleFunc("POST /api/wristbands/verify", a.requireStaff(nursingHandoffs, a.verifyWristband))
		mux.HandleFunc("GET /api/beds", a.requireStaff(bedRead, a.bedOverview))
		mux.HandleFunc("GET /api/bed-patients", a.requireStaff(bedManage, a.patients))
		mux.HandleFunc("POST /api/bed-patients/search", a.requireStaff(bedManage, a.searchPatients))
		mux.HandleFunc("GET /api/cleaning", a.requireStaff(bedClean, a.cleaningWorklist))
		mux.HandleFunc("POST /api/wards", a.requireStaff(bedManage, a.createWard))
		mux.HandleFunc("PATCH /api/wards/{id}", a.requireStaff(bedManage, a.updateWardDepartment))
		mux.HandleFunc("POST /api/beds", a.requireStaff(bedManage, a.createBed))
		mux.HandleFunc("PATCH /api/beds/{id}", a.requireStaff(bedManage, a.updateBed))
		mux.HandleFunc("POST /api/admissions", a.requireStaff(bedManage, a.requestAdmission))
		mux.HandleFunc("POST /api/admissions/{id}/review-department", a.requireStaff(bedManage, a.assignAdmissionReviewDepartment))
		mux.HandleFunc("POST /api/admissions/{id}/verify-requirements", a.requireStaff(bedWard, a.verifyBedRequirements))
		mux.HandleFunc("POST /api/admissions/{id}/revise-requirements", a.requireStaff(bedWard, a.reviseBedRequirements))
		mux.HandleFunc("POST /api/admissions/{id}/reserve", a.requireStaff(bedManage, a.reserveBed))
		mux.HandleFunc("POST /api/admissions/{id}/transfers", a.requireStaff(bedManage, a.reserveTransfer))
		mux.HandleFunc("POST /api/admissions/{id}/transfers/{transferId}/{action}", a.transferAction)
		mux.HandleFunc("POST /api/admissions/{id}/cancel", a.requireStaff(bedManage, a.cancelAdmission))
		mux.HandleFunc("POST /api/admissions/{id}/accept", a.requireStaff(bedWard, a.acceptAdmission))
		mux.HandleFunc("POST /api/admissions/{id}/place", a.requireStaff(bedWard, a.placePatient))
		mux.HandleFunc("POST /api/admissions/{id}/acknowledge-handoff", a.requireStaff(bedWard, a.acknowledgeBedHandoff))
		mux.HandleFunc("POST /api/admissions/{id}/discharge", a.requireStaff(bedWard, a.dischargePatient))
		mux.HandleFunc("POST /api/cleaning/{id}/complete", a.requireStaff(bedClean, a.completeCleaning))
		mux.HandleFunc("GET /api/admissions/{id}/events", a.requireStaff(bedRead, a.admissionHistory))
		mux.HandleFunc("POST /api/waitlist", a.requireStaff(receptionWrite, a.joinWaitlist))
		mux.HandleFunc("GET /api/waitlist", a.requireStaff(receptionRead, a.listWaitlist))
		mux.HandleFunc("GET /api/waitlist/released", a.requireStaff(receptionRead, a.releasedWaitlistTimes))
		mux.HandleFunc("POST /api/waitlist/offers", a.requireStaff(receptionWrite, a.offerWaitlist))
		mux.HandleFunc("POST /api/waitlist/offers/{id}/actions", a.requireStaff(receptionWrite, a.waitlistOfferAction))
		mux.HandleFunc("POST /api/waitlist/{id}/remove", a.requireStaff(receptionWrite, a.removeWaitlistEntry))
		mux.HandleFunc("GET /api/waitlist/{id}/events", a.requireStaff(receptionRead, a.waitlistHistory))
		if a.real {
			mux.HandleFunc("POST /api/setup", a.completeSetup)
			mux.HandleFunc("POST /api/setup/verify", a.verifySetupToken)
			mux.HandleFunc("POST /api/staff/login", a.passwordLogin)
			mux.HandleFunc("POST /api/staff/password", a.requireStaff(staffSelf, a.changeOwnPassword))
		}
		// The judging demo opens the same features through its one-click accounts.
		if a.real || a.demoSignIn {
			mux.HandleFunc("GET /api/staff/accounts", a.requireStaff(staffManage, a.listAccounts))
			mux.HandleFunc("POST /api/staff/accounts", a.requireStaff(staffManage, a.createAccount))
			mux.HandleFunc("PATCH /api/staff/accounts/{id}", a.requireStaff(staffManage, a.updateAccount))
			mux.HandleFunc("GET /api/staff/accounts/{id}/assignments", a.requireStaff(staffManage, a.accountAssignments))
			mux.HandleFunc("POST /api/staff/accounts/{id}/assignments", a.requireStaff(staffManage, a.addAssignment))
			mux.HandleFunc("DELETE /api/staff/accounts/{id}/assignments/{assignmentId}", a.requireStaff(staffManage, a.retireAssignment))
			mux.HandleFunc("GET /api/facility", a.requireStaff(staffManage, a.getFacility))
			mux.HandleFunc("PUT /api/facility", a.requireStaff(staffManage, a.updateFacility))
			mux.HandleFunc("POST /api/facility/departments", a.requireStaff(staffManage, a.createDepartment))
			mux.HandleFunc("PATCH /api/facility/departments/{id}", a.requireStaff(staffManage, a.updateDepartment))
			mux.HandleFunc("POST /api/customer/register", a.customerRegister)
			mux.HandleFunc("POST /api/customer/login", a.customerLogin)
			mux.HandleFunc("POST /api/customer/logout", a.requireCustomer(a.customerLogout))
			mux.HandleFunc("GET /api/customer/me", a.requireCustomer(a.customerMe))
			mux.HandleFunc("GET /api/customer/dependents", a.requireCustomer(a.customerDependents))
			mux.HandleFunc("POST /api/customer/dependents", a.requireCustomer(a.customerAddDependent))
			mux.HandleFunc("DELETE /api/customer/dependents/{id}", a.requireCustomer(a.customerRemoveDependent))
			mux.HandleFunc("GET /api/customer/booking-requests", a.requireCustomer(a.customerBookingRequests))
			mux.HandleFunc("POST /api/customer/booking-requests", a.requireCustomer(a.customerCreateBookingRequest))
			mux.HandleFunc("POST /api/customer/booking-requests/{id}/cancel", a.requireCustomer(a.customerCancelBookingRequest))
			mux.HandleFunc("GET /api/booking-requests", a.requireStaff(receptionRead, a.listBookingRequests))
			mux.HandleFunc("POST /api/booking-requests/{id}/decision", a.requireStaff(receptionWrite, a.decideBookingRequest))
		}
		if a.demoSignIn {
			mux.HandleFunc("GET /api/staff/demo-accounts", a.demoAccounts)
			mux.HandleFunc("POST /api/staff/demo-login", a.demoLogin)
		}
		mux.HandleFunc("GET /api/staff/directory", a.requireStaff(staffSelf, a.staffDirectory))
		mux.HandleFunc("GET /api/staff/assignments", a.requireStaff(staffSelf, a.myAssignments))
		mux.HandleFunc("POST /api/staff/assignments/select", a.requireStaff(staffSelf, a.selectAssignment))
		mux.HandleFunc("DELETE /api/staff/session", a.requireStaff(staffSelf, a.logoutStaff))
		mux.HandleFunc("GET /api/scheduling-policy/versions", a.requireStaff(schedulePublish, a.schedulingVersions))
		mux.HandleFunc("POST /api/scheduling-policy/versions", a.requireStaff(schedulePublish, a.publishSchedulingPolicy))
	}
	return mux
}
