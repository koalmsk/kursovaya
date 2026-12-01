package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	_ "github.com/lib/pq"
)

const createTrackingTable = `
		CREATE TABLE IF NOT EXISTS tracking_events (
			tracking_number text NOT NULL,
			stage integer NOT NULL CHECK (stage BETWEEN 0 AND 2),
			created_at timestamptz NOT NULL DEFAULT now(),
			PRIMARY KEY (tracking_number, stage)
		)`

var statuses = [...]string{"Принято", "В пути", "Доставлено"}

type event struct {
	Status string    `json:"status"`
	Time   time.Time `json:"time"`
}

func handlers(db *sql.DB, shipmentsURL string) http.Handler {
	client := &http.Client{Timeout: 3 * time.Second}
	mux := http.NewServeMux()

	// Both routes verify the number over HTTP before using the tracking table.
	withShipment := func(handle func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			number := r.PathValue("number")
			request, err := http.NewRequestWithContext(r.Context(), http.MethodGet,
				shipmentsURL+"/api/shipments/"+url.PathEscape(number), nil)
			if err != nil {
				http.Error(w, "shipments unavailable", http.StatusBadGateway)
				return
			}
			response, err := client.Do(request)
			if err != nil {
				log.Print(err)
				http.Error(w, "shipments unavailable", http.StatusBadGateway)
				return
			}
			response.Body.Close()
			switch response.StatusCode {
			case http.StatusNotFound:
				http.Error(w, "shipment not found", http.StatusNotFound)
				return
			case http.StatusOK:
			default:
				http.Error(w, "shipments unavailable", http.StatusBadGateway)
				return
			}

			// Existing shipments get their initial event on first use of tracking.
			_, err = db.ExecContext(r.Context(), `
				INSERT INTO tracking_events (tracking_number, stage)
				VALUES ($1, 0) ON CONFLICT DO NOTHING`, number)
			if err != nil {
				databaseError(w, err)
				return
			}
			handle(w, r, number)
		}
	}

	mux.HandleFunc("GET /api/tracking/{number}", withShipment(func(w http.ResponseWriter, r *http.Request, number string) {
		rows, err := db.QueryContext(r.Context(), `
			SELECT stage, created_at FROM tracking_events
			WHERE tracking_number = $1 ORDER BY stage`, number)
		if err != nil {
			databaseError(w, err)
			return
		}
		defer rows.Close()

		var history []event
		for rows.Next() {
			var stage int
			var entry event
			if err := rows.Scan(&stage, &entry.Time); err != nil {
				databaseError(w, err)
				return
			}
			entry.Status = statuses[stage]
			history = append(history, entry)
		}
		if err := rows.Err(); err != nil {
			databaseError(w, err)
			return
		}

		writeJSON(w, http.StatusOK, struct {
			TrackingNumber string  `json:"tracking_number"`
			CurrentStatus  string  `json:"current_status"`
			History        []event `json:"history"`
		}{number, history[len(history)-1].Status, history})
	}))

	mux.HandleFunc("POST /api/tracking/{number}/events", withShipment(func(w http.ResponseWriter, r *http.Request, number string) {
		var input struct {
			Status string `json:"status"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&input); err != nil || decoder.Decode(new(any)) != io.EOF {
			http.Error(w, "expected a JSON object with status", http.StatusBadRequest)
			return
		}

		var stage int
		switch input.Status {
		case statuses[1]:
			stage = 1
		case statuses[2]:
			stage = 2
		default:
			http.Error(w, "unknown or invalid next status", http.StatusBadRequest)
			return
		}

		// Inserting the same stage concurrently is safe because it is unique per number.
		entry := event{Status: input.Status}
		err := db.QueryRowContext(r.Context(), `
			INSERT INTO tracking_events (tracking_number, stage)
			SELECT $1, $2 WHERE EXISTS (
				SELECT 1 FROM tracking_events WHERE tracking_number = $1 AND stage = $3
			)
			ON CONFLICT DO NOTHING
			RETURNING created_at`, number, stage, stage-1).Scan(&entry.Time)
		if err == sql.ErrNoRows {
			http.Error(w, "status is repeated or out of order", http.StatusConflict)
			return
		}
		if err != nil {
			databaseError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, entry)
	}))
	return mux
}

func databaseError(w http.ResponseWriter, err error) {
	log.Print(err)
	http.Error(w, "tracking database error", http.StatusInternalServerError)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}

func main() {
	db, err := sql.Open("postgres", os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	_, err = db.ExecContext(ctx, createTrackingTable)
	cancel()
	if err != nil {
		log.Fatal(err)
	}

	shipmentsURL := strings.TrimRight(os.Getenv("SHIPMENTS_URL"), "/")
	if shipmentsURL == "" {
		shipmentsURL = "http://127.0.0.1:8080"
	}
	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8081"
	}

	server := http.Server{
		Addr: addr, Handler: handlers(db, shipmentsURL), ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("tracking listening on %s", addr)
	log.Fatal(server.ListenAndServe())
}
