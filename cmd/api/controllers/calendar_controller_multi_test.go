package controllers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simple-arq-golang/cmd/api/domains/calendar"
)

// ---------------------------------------------------------------------------
// Tarea 4 (asignaciones múltiples por día, chunk 3): rutas direccionadas por
// id. setupCalendarRouter/mockCalendarService viven en
// calendar_controller_test.go — este archivo solo agrega los seis tests que
// el brief pide con sus nombres exactos.
// ---------------------------------------------------------------------------

// TestPostAssignment_201: body con date y kind="training" responde 201 con
// id y position.
func TestPostAssignment_201(t *testing.T) {
	date := "2026-03-24"
	svc := &mockCalendarService{createAssignmentFn: func(ctx *gin.Context, groupID, callerID int64, req calendar.CalendarDayRequest) (*calendar.CalendarDayResponse, error) {
		return &calendar.CalendarDayResponse{ID: 42, GroupID: groupID, Kind: req.Kind, Position: 1}, nil
	}}
	router := setupCalendarRouter(svc, 7)
	sessionID := int64(12)
	body, _ := json.Marshal(calendar.CalendarDayRequest{Date: &date, Kind: "training", SessionID: &sessionID})
	req := httptest.NewRequest(http.MethodPost, "/groups/1/calendar", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusCreated, rec.Code)
	var parsed calendar.CalendarDayResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &parsed))
	assert.Equal(t, int64(42), parsed.ID)
	assert.Equal(t, 1, parsed.Position)
}

// TestPostAssignment_SinDate_400: body sin date responde 400 con shape
// {"message": ...}.
func TestPostAssignment_SinDate_400(t *testing.T) {
	svc := &mockCalendarService{}
	router := setupCalendarRouter(svc, 7)
	body, _ := json.Marshal(calendar.CalendarDayRequest{Kind: "training"})
	req := httptest.NewRequest(http.MethodPost, "/groups/1/calendar", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusBadRequest, rec.Code)
	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &parsed))
	_, hasMessage := parsed["message"]
	assert.True(t, hasMessage, "el body debe tener shape {\"message\": ...}")
}

// TestPutAssignment_IDNoNumerico_400: un assignmentId no numérico responde
// 400.
func TestPutAssignment_IDNoNumerico_400(t *testing.T) {
	svc := &mockCalendarService{}
	router := setupCalendarRouter(svc, 7)
	body, _ := json.Marshal(calendar.CalendarDayRequest{Kind: "rest"})
	req := httptest.NewRequest(http.MethodPut, "/groups/1/calendar/assignments/no-es-un-id", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

// TestDeleteAssignment_204: borrar una asignación por id responde 204.
func TestDeleteAssignment_204(t *testing.T) {
	var capturedID int64
	svc := &mockCalendarService{deleteAssignmentFn: func(ctx *gin.Context, assignmentID, callerID int64) error {
		capturedID = assignmentID
		return nil
	}}
	router := setupCalendarRouter(svc, 7)
	req := httptest.NewRequest(http.MethodDelete, "/groups/1/calendar/assignments/42", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNoContent, rec.Code)
	assert.Equal(t, int64(42), capturedID)
}

// TestDeleteDay_204: la ruta por fecha (vacía el día completo) sigue
// respondiendo 204 — es ClearDay, no un handler nuevo.
func TestDeleteDay_204(t *testing.T) {
	svc := &mockCalendarService{clearDayFn: func(ctx *gin.Context, groupID, callerID int64, date time.Time) error {
		return nil
	}}
	router := setupCalendarRouter(svc, 7)
	req := httptest.NewRequest(http.MethodDelete, "/groups/1/calendar/2026-03-24", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNoContent, rec.Code)
}

// TestRutaViejaPutPorFecha_404: PUT /groups/1/calendar/2026-03-24 (el upsert
// viejo por fecha) ya no existe.
func TestRutaViejaPutPorFecha_404(t *testing.T) {
	svc := &mockCalendarService{}
	router := setupCalendarRouter(svc, 7)
	body, _ := json.Marshal(calendar.CalendarDayRequest{Kind: "rest"})
	req := httptest.NewRequest(http.MethodPut, "/groups/1/calendar/2026-03-24", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNotFound, rec.Code)
}
