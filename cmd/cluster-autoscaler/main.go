// Command cluster-autoscaler is the cluster-level component of the autoscaler
// plugin. It computes the metrics the root autoscaler asks for from the
// cluster resource abstractor.
package main

import (
	"log"
	"net/http"
	"time"

	"gonsoos/oakestra-autoscaler/internal/cluster/server"
	"gonsoos/oakestra-autoscaler/internal/env"
	"gonsoos/oakestra-autoscaler/internal/resourceabstractor"
	"gonsoos/oakestra-autoscaler/logger"
)

func main() {
	// The cluster's resource abstractor.
	ra, err := resourceabstractor.FromEnv()
	if err != nil {
		log.Fatal(err)
	}
	port := env.String("AUTOSCALER_PORT", "10006")

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           server.Handler(ra),
		ReadHeaderTimeout: 5 * time.Second,
	}
	logger.InfoLogger("cluster autoscaler listening on :%s", port)
	log.Fatal(srv.ListenAndServe())
}
