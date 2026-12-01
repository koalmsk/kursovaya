package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
)

const trackingPath = "/api/tracking/S-TEST"

func shipmentStub(t *testing.T, status int) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/shipments/S-TEST" {
			t.Errorf("unexpected shipments request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(status)
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func trackingRequest(t *testing.T, handler http.Handler, method, path, body string, status int) *httptest.ResponseRecorder {
	t.Helper()
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(method, path, strings.NewReader(body)))
	if response.Code != status {
		t.Fatalf("%s %s: got %d, want %d; body: %s", method, path, response.Code, status, response.Body)
	}
	return response
}

func TestShipmentLookupErrors(t *testing.T) {
	for _, tc := range []struct {
		name           string
		upstreamStatus int
		want           int
	}{
		{"unknown number", http.StatusNotFound, http.StatusNotFound},
		{"shipments error", http.StatusInternalServerError, http.StatusBadGateway},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler := handlers(nil, shipmentStub(t, tc.upstreamStatus))
			trackingRequest(t, handler, http.MethodGet, trackingPath, "", tc.want)
			trackingRequest(t, handler, http.MethodPost, trackingPath+"/events", `{"status":"В пути"}`, tc.want)
		})
	}
}

func TestTrackingHistory(t *testing.T) {
	dsn := os.Getenv("TRACKING_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TRACKING_TEST_DATABASE_URL to test with PostgreSQL")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	// A temporary table lives on one connection and shadows the application's table.
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(t.Context(), strings.Replace(createTrackingTable, "CREATE TABLE", "CREATE TEMP TABLE", 1)); err != nil {
		t.Fatal(err)
	}

	shipmentsURL := shipmentStub(t, http.StatusOK)
	handler := handlers(db, shipmentsURL)

	checkHistory := func(want ...string) {
		t.Helper()
		response := trackingRequest(t, handler, http.MethodGet, trackingPath, "", http.StatusOK)
		var history struct {
			TrackingNumber string  `json:"tracking_number"`
			CurrentStatus  string  `json:"current_status"`
			History        []event `json:"history"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &history); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, entry := range history.History {
			if entry.Time.IsZero() {
				t.Errorf("missing time for %q", entry.Status)
			}
			got = append(got, entry.Status)
		}
		if history.TrackingNumber != "S-TEST" || history.CurrentStatus != want[len(want)-1] || !slices.Equal(got, want) {
			t.Fatalf("unexpected tracking response: %s; want history %v", response.Body, want)
		}
	}
	post := func(body string, status int) {
		t.Helper()
		trackingRequest(t, handler, http.MethodPost, trackingPath+"/events", body, status)
	}

	checkHistory("Принято")
	post(`{"status":"ошибка"}`, http.StatusBadRequest)
	post(`{"status":"Доставлено"}`, http.StatusConflict)
	post(`{"status":"В пути"}`, http.StatusCreated)
	post(`{"status":"В пути"}`, http.StatusConflict)
	checkHistory("Принято", "В пути")
	post(`{"status":"Доставлено"}`, http.StatusCreated)

	handler = handlers(db, shipmentsURL)
	checkHistory("Принято", "В пути", "Доставлено")
}
