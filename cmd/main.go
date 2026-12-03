package main

import (
	"fmt"
	"log"
	"os"
	"time"
)

const queryInterval = 15 * time.Second

func main() {
	if len(os.Args) != 2 {
		log.Fatalf("usage: %s <job-id>", os.Args[0])
	}
	jobID := os.Args[1]

	ticker := time.NewTicker(queryInterval)
	defer ticker.Stop()

	for ; true; <-ticker.C {
		job, err := QueryJob(jobID)
		if err != nil {
			// Keep polling: the resource abstractor may be briefly unavailable.
			log.Print(err)
			continue
		}
		fmt.Println(job)
	}
}
