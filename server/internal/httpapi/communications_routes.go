package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"salesdeal/server/internal/ingestion"
)

const (
	communicationsBatchBodyLimit = 10 * 1024 * 1024
	communicationsBatchMaxItems  = 100
)

func registerCommunicationsRoutes(mux *http.ServeMux, deps Dependencies) {
	mux.HandleFunc("POST /api/communications:batch", communicationsBatch(deps))
}

func communicationsBatch(deps Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if deps.DeviceAuth == nil {
			writeError(w, http.StatusUnauthorized)
			return
		}
		device, err := deps.DeviceAuth.Device(r)
		if err != nil {
			writeDeviceAuthError(w, err)
			return
		}
		if deps.IngestionService == nil {
			writeError(w, http.StatusNotImplemented)
			return
		}

		input, ok := decodeCommunicationsBatch(w, r)
		if !ok {
			return
		}

		result, err := deps.IngestionService.IngestBatch(r.Context(), device.UserID, input)
		if err != nil {
			writeError(w, http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, result)
	}
}

func decodeCommunicationsBatch(w http.ResponseWriter, r *http.Request) (ingestion.BatchInput, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, communicationsBatchBodyLimit)
	decoder := json.NewDecoder(r.Body)

	var input ingestion.BatchInput
	if err := decoder.Decode(&input); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			writeError(w, http.StatusRequestEntityTooLarge)
			return ingestion.BatchInput{}, false
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return ingestion.BatchInput{}, false
	}

	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			writeError(w, http.StatusRequestEntityTooLarge)
			return ingestion.BatchInput{}, false
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return ingestion.BatchInput{}, false
	}

	if input.Messages == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "messages must be an array"})
		return ingestion.BatchInput{}, false
	}
	if len(input.Messages) > communicationsBatchMaxItems {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "messages exceeds maximum batch size"})
		return ingestion.BatchInput{}, false
	}
	return input, true
}
