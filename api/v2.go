package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/gorilla/mux"
	"github.com/rainbowmga/timetravel/entity"
	"github.com/rainbowmga/timetravel/service"
)

// GET /api/v2/records/{id}?version={n}
func (a *API) GetRecordsV2(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := mux.Vars(r)["id"]

	idNumber, err := strconv.ParseInt(id, 10, 32)
	if err != nil || idNumber <= 0 {
		err := writeError(w, "invalid id; id must be a positive number", http.StatusBadRequest)
		logError(err)
		return
	}

	vrs, ok := a.records.(service.VersionedRecordService)
	if !ok {
		err := writeError(w, "time travel not supported by backend", http.StatusNotImplemented)
		logError(err)
		return
	}

	versionStr := r.URL.Query().Get("version")
	if versionStr == "" {
		rec, err := vrs.GetLatestRecordVersion(ctx, int(idNumber))
		if err != nil {
			err := writeError(w, fmt.Sprintf("record of id %v does not exist", idNumber), http.StatusBadRequest)
			logError(err)
			return
		}
		err = writeJSON(w, rec, http.StatusOK)
		logError(err)
		return
	}

	versionNum, err := strconv.ParseInt(versionStr, 10, 32)
	if err != nil || versionNum <= 0 {
		err := writeError(w, "invalid version; version must be a positive number", http.StatusBadRequest)
		logError(err)
		return
	}

	rec, err := vrs.GetRecordVersion(ctx, int(idNumber), int(versionNum))
	if err != nil {
		err := writeError(w, fmt.Sprintf("record of id %v with version %v does not exist", idNumber, versionNum), http.StatusBadRequest)
		logError(err)
		return
	}

	err = writeJSON(w, rec, http.StatusOK)
	logError(err)
}

// GET /api/v2/records/{id}/versions
func (a *API) ListRecordVersionsV2(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := mux.Vars(r)["id"]

	idNumber, err := strconv.ParseInt(id, 10, 32)
	if err != nil || idNumber <= 0 {
		err := writeError(w, "invalid id; id must be a positive number", http.StatusBadRequest)
		logError(err)
		return
	}

	vrs, ok := a.records.(service.VersionedRecordService)
	if !ok {
		err := writeError(w, "time travel not supported by backend", http.StatusNotImplemented)
		logError(err)
		return
	}

	versions, err := vrs.ListRecordVersions(ctx, int(idNumber))
	if err != nil {
		err := writeError(w, fmt.Sprintf("record of id %v does not exist", idNumber), http.StatusBadRequest)
		logError(err)
		return
	}

	err = writeJSON(w, versions, http.StatusOK)
	logError(err)
}

// POST /api/v2/records/{id}
// Applies updates to latest version and creates a new version snapshot.
func (a *API) PostRecordsV2(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := mux.Vars(r)["id"]

	idNumber, err := strconv.ParseInt(id, 10, 32)
	if err != nil || idNumber <= 0 {
		err := writeError(w, "invalid id; id must be a positive number", http.StatusBadRequest)
		logError(err)
		return
	}

	vrs, ok := a.records.(service.VersionedRecordService)
	if !ok {
		err := writeError(w, "time travel not supported by backend", http.StatusNotImplemented)
		logError(err)
		return
	}

	var body map[string]*string
	err = json.NewDecoder(r.Body).Decode(&body)
	if err != nil {
		err := writeError(w, "invalid input; could not parse json", http.StatusBadRequest)
		logError(err)
		return
	}

	// If the record doesn't exist yet, create it via v1 CreateRecord semantics by calling Post v1 path:
	// easiest is to attempt v2 update; if it fails with does-not-exist, fall back to CreateRecord.
	rec, err := vrs.UpdateLatestRecord(ctx, int(idNumber), body)
	if err != nil {
		// Try create if missing: create uses non-nil values only (same as v1 behavior).
		// We delegate to v1 handler logic by building the record map.
		recordMap := map[string]string{}
		for key, value := range body {
			if value != nil {
				recordMap[key] = *value
			}
		}
		createErr := a.records.CreateRecord(ctx, entity.Record{ID: int(idNumber), Data: recordMap})
		if createErr != nil {
			errInWriting := writeError(w, ErrInternal.Error(), http.StatusInternalServerError)
			logError(err)
			logError(createErr)
			logError(errInWriting)
			return
		}
		rec, err = vrs.GetLatestRecordVersion(ctx, int(idNumber))
		if err != nil {
			errInWriting := writeError(w, ErrInternal.Error(), http.StatusInternalServerError)
			logError(err)
			logError(errInWriting)
			return
		}
	}

	err = writeJSON(w, rec, http.StatusOK)
	logError(err)
}

