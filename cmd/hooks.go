package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"time"

	"gonsoos/oakestra-autoscaler/logger"
)

// Paths on which the autoscaler receives the resource abstractor's hook calls.
const (
	appCreatePath = "/hooks/applications/create"
	appUpdatePath = "/hooks/applications/update"
)

// maxHookBody bounds the application document a hook call may carry.
const maxHookBody = 10 << 20

// application is the part of an application document the autoscaler uses.
// Extra holds the SLA's per-addon metadata, keyed by addon name.
type application struct {
	ID    string                     `json:"_id"` // empty in pre_create: the application isn't stored yet
	Name  string                     `json:"application_name"`
	Extra map[string]json.RawMessage `json:"extra"`
}

// startHookServer listens on AUTOSCALER_PORT and serves the webhook endpoints in
// the background. It returns once the port is bound, so hooks registered
// afterwards can always be delivered.
func startHookServer() error {
	port := os.Getenv("AUTOSCALER_PORT")
	if port == "" {
		return fmt.Errorf("AUTOSCALER_PORT must be set")
	}
	ln, err := net.Listen("tcp", ":"+port)
	if err != nil {
		return fmt.Errorf("could not listen for hooks: %w", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST "+appCreatePath, handleApplicationCreate)
	mux.HandleFunc("POST "+appUpdatePath, handleApplicationUpdate)

	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := srv.Serve(ln); err != nil {
			logger.ErrorLogger("hook server stopped: %v", err)
			os.Exit(1)
		}
	}()
	return nil
}

// readHookBody reads the application document of a synchronous hook call. On
// failure it answers with an error status, which makes the resource abstractor
// go on with the unchanged document.
func readHookBody(w http.ResponseWriter, r *http.Request) ([]byte, *application, bool) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxHookBody))
	if err != nil {
		logger.WarnLogger("could not read hook request on %s: %v", r.URL.Path, err)
		http.Error(w, "could not read body", http.StatusBadRequest)
		return nil, nil, false
	}
	var app application
	if err := json.Unmarshal(body, &app); err != nil {
		logger.WarnLogger("bad hook request on %s: %v", r.URL.Path, err)
		http.Error(w, "invalid application document", http.StatusBadRequest)
		return nil, nil, false
	}
	return body, &app, true
}

// passThrough answers a synchronous hook call with the document it received.
// The resource abstractor stores whatever JSON a sync hook returns, so the
// body is echoed byte for byte to leave the application unchanged.
func passThrough(w http.ResponseWriter, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(body); err != nil {
		logger.WarnLogger("could not answer hook call: %v", err)
	}
}

// handleApplicationCreate (pre_create) sets the autoscaler's configuration from
// the new application's SLA 'extra' field, or to the default if it sets none.
func handleApplicationCreate(w http.ResponseWriter, r *http.Request) {
	body, app, ok := readHookBody(w, r)
	if !ok {
		return
	}

	cfg := configFromApplication(app)
	setConfig(cfg)
	logger.InfoLogger("application %s being created, autoscaler config: %+v", app.Name, cfg)
	passThrough(w, body)
}

// handleApplicationUpdate (pre_update) is a stub. Note that its body holds only
// the fields being changed plus the application's _id, not the whole document.
func handleApplicationUpdate(w http.ResponseWriter, r *http.Request) {
	body, app, ok := readHookBody(w, r)
	if !ok {
		return
	}

	// TODO: react to application updates.
	logger.InfoLogger("application %s being updated, ignoring", app.ID)
	passThrough(w, body)
}
