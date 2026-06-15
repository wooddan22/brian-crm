package httpapi

import (
	"encoding/json"
	"net/http"

	"salesdeal/server/internal/devices"
	"salesdeal/server/internal/domain"
	"salesdeal/server/internal/ingestion"
)

type Dependencies struct {
	UserService       UserService
	Auth              Authenticator
	InviteAuthService InviteAuthService
	DeviceService     DeviceService
	DeviceAuth        DeviceAuthenticator
	IngestionService  ingestion.Service
}

func NewRouter(deps Dependencies) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz)
	mux.HandleFunc("GET /schema/domain-summary", domainSummary)
	registerCommunicationsRoutes(mux, deps)
	registerUserRoutes(mux, deps)
	registerDeviceRoutes(mux, deps)
	return mux
}

func healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func domainSummary(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"organization_lifecycle_statuses": domain.OrganizationLifecycleStatuses,
		"deal_statuses":                   domain.DealStatuses,
		"communication_processing":        domain.CommunicationProcessingStatuses,
		"ai_triage_outcomes":              domain.AITriageOutcomes,
	})
}

func writeDeviceAuthError(w http.ResponseWriter, err error) {
	if devices.IsAuthError(err) {
		writeError(w, http.StatusUnauthorized)
		return
	}
	writeError(w, http.StatusUnauthorized)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
