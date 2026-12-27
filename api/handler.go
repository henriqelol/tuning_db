// Package api exposes the tuning calculation over HTTP.
package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/henriqelol/tunning_db/tuning"
)

const maxBodyBytes = 1 << 20

// NewRouter registers the API routes.
func NewRouter() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /tune", handleTune)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	return mux
}

type tuneResponse struct {
	Input  tuning.Input  `json:"input"`
	Params tuning.Params `json:"params"`
}

func handleTune(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()

	var in tuning.Input
	if err := dec.Decode(&in); err != nil {
		if errors.Is(err, io.EOF) {
			err = errors.New("empty body: send memory_gb and vcpus")
		}
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	if err := in.Normalize(); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	params := tuning.Calculate(in)

	if wantsCNF(r) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Content-Disposition", `inline; filename="tuning_db.cnf"`)
		_, _ = io.WriteString(w, params.CNF(in))
		return
	}
	writeJSON(w, http.StatusOK, tuneResponse{Input: in, Params: params})
}

// wantsCNF reports whether the client asked for ?format=cnf or Accept: text/plain.
func wantsCNF(r *http.Request) bool {
	if f := r.URL.Query().Get("format"); f != "" {
		return strings.EqualFold(f, "cnf")
	}
	return strings.Contains(r.Header.Get("Accept"), "text/plain")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
