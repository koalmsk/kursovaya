package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	_ "github.com/lib/pq"
)

type route struct {
	Origin      string `json:"origin"`
	Destination string `json:"destination"`
}

type shipment struct {
	TrackingNumber string `json:"tracking_number"`
	Route          route  `json:"route"`
}

func respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}

func handlers(db *sql.DB) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/shipments", func(w http.ResponseWriter, r *http.Request) {
		var input route
		body := http.MaxBytesReader(w, r.Body, 8192)
		defer body.Close()
		decoder := json.NewDecoder(body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&input); err != nil {
			http.Error(w, "invalid JSON", 400)
			return
		}
		if err := decoder.Decode(new(any)); err != io.EOF {
			http.Error(w, "expected one JSON object", 400)
			return
		}
		input.Origin = strings.TrimSpace(input.Origin)
		input.Destination = strings.TrimSpace(input.Destination)
		if input.Origin == "" || input.Destination == "" {
			http.Error(w, "origin and destination are required", 400)
			return
		}
		s := shipment{TrackingNumber: "S-" + rand.Text(), Route: input}
		_, err := db.ExecContext(r.Context(), "INSERT INTO shipments (tracking_number, origin, destination) VALUES ($1,$2,$3)", s.TrackingNumber, input.Origin, input.Destination)
		if err != nil {
			log.Print(err)
			http.Error(w, "could not save shipment", 500)
			return
		}
		w.Header().Set("Location", "/api/shipments/"+s.TrackingNumber)
		respond(w, http.StatusCreated, s)
	})
	mux.HandleFunc("GET /api/shipments/{number}", func(w http.ResponseWriter, r *http.Request) {
		s := shipment{TrackingNumber: r.PathValue("number")}
		err := db.QueryRowContext(r.Context(), "SELECT origin,destination FROM shipments WHERE tracking_number=$1", s.TrackingNumber).Scan(&s.Route.Origin, &s.Route.Destination)
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "shipment not found", 404)
			return
		}
		if err != nil {
			log.Print(err)
			http.Error(w, "could not read shipment", 500)
			return
		}
		respond(w, http.StatusOK, s)
	})
	return mux
}

func main() {
	db, err := sql.Open("postgres", os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err = db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS shipments (
 tracking_number text PRIMARY KEY, origin text NOT NULL, destination text NOT NULL)`)
	if err != nil {
		log.Fatal(err)
	}
	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	log.Printf("shipments listening on %s", addr)
	server := http.Server{Addr: addr, Handler: handlers(db), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(server.ListenAndServe())
}
