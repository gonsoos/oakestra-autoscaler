package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"time"
)

var httpClient = &http.Client{Timeout: 10 * time.Second}

// resourceAbstractorAddr builds the root resource abstractor base URL from the
// same env vars Oakestra's root services use.
func resourceAbstractorAddr() (string, error) {
	host := os.Getenv("RESOURCE_ABSTRACTOR_URL")
	port := os.Getenv("RESOURCE_ABSTRACTOR_PORT")
	if host == "" || port == "" {
		return "", fmt.Errorf("RESOURCE_ABSTRACTOR_URL and RESOURCE_ABSTRACTOR_PORT must be set")
	}
	return fmt.Sprintf("http://%s:%s", host, port), nil
}

// QueryJob fetches a job, including its instance_list with per-instance
// cpu_percent/memory_percent and their history, from the root resource abstractor.
func QueryJob(jobID string) (map[string]any, error) {
	base, err := resourceAbstractorAddr()
	if err != nil {
		return nil, err
	}

	resp, err := httpClient.Get(base + "/api/v1/jobs/" + url.PathEscape(jobID))
	if err != nil {
		return nil, fmt.Errorf("could not query job %s: %w", jobID, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("querying job %s: unexpected status %s", jobID, resp.Status)
	}

	var job map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&job); err != nil {
		return nil, fmt.Errorf("could not decode job %s: %w", jobID, err)
	}
	return job, nil
}
