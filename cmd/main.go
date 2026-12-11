package main

import (
	"log"
	"time"
)

const queryInterval = 15 * time.Second

func main() {
	if err := startHookServer(); err != nil {
		log.Fatal(err)
	}
	// Retry: the resource abstractor may not be up yet.
	for {
		err := registerHooks()
		if err == nil {
			break
		}
		log.Print(err)
		time.Sleep(queryInterval)
	}

	ticker := time.NewTicker(queryInterval)
	defer ticker.Stop()

	var count time.Duration
	for ; true; <-ticker.C {
		count += queryInterval
		if count >= time.Minute {
			break
		}
	}
}
