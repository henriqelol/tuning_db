package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/henriqelol/tuning_db/api"
)

func main() {
	addr := ":8080"
	if port := os.Getenv("PORT"); port != "" {
		addr = ":" + port
	}

	srv := &http.Server{
		Addr:              addr,
		Handler:           api.NewRouter(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
	}

	log.Printf("tuning_db listening on %s", addr)
	log.Fatal(srv.ListenAndServe())
}
