package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"time"
)

var httpClient = &http.Client{Timeout: 10 * time.Second}

// serviceAddr builds an http base URL from a host and a port env var.
func serviceAddr(hostEnv, portEnv string) (string, error) {
	host := os.Getenv(hostEnv)
	port := os.Getenv(portEnv)
	if host == "" || port == "" {
		return "", fmt.Errorf("%s and %s must be set", hostEnv, portEnv)
	}
	return fmt.Sprintf("http://%s:%s", host, port), nil
}

// resourceAbstractorAddr builds the root resource abstractor base URL from the
// same env vars Oakestra's root services use.
func resourceAbstractorAddr() (string, error) {
	return serviceAddr("RESOURCE_ABSTRACTOR_URL", "RESOURCE_ABSTRACTOR_PORT")
}

// autoscalerAddr is the base URL under which the resource abstractor reaches
// this autoscaler's webhook endpoints.
func autoscalerAddr() (string, error) {
	return serviceAddr("AUTOSCALER_URL", "AUTOSCALER_PORT")
}

// callResourceAbstractor sends body (if not nil) as JSON to the resource
// abstractor, expects status want and decodes the response into out (if not nil).
func callResourceAbstractor(method, path string, body, out any, want int) error {
	base, err := resourceAbstractorAddr()
	if err != nil {
		return err
	}

	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("%s %s: could not encode body: %w", method, path, err)
		}
		reqBody = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, base+path, reqBody)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != want {
		return fmt.Errorf("%s %s: unexpected status %s", method, path, resp.Status)
	}
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return fmt.Errorf("%s %s: could not decode response: %w", method, path, err)
		}
	}
	return nil
}

// hook is a resource abstractor hook, see
// https://oakestra.io/docs/manuals/extending-oakestra/hooks/
type hook struct {
	ID         string   `json:"_id,omitempty"`
	HookName   string   `json:"hook_name"`
	WebhookURL string   `json:"webhook_url"`
	Entity     string   `json:"entity"`
	Events     []string `json:"events"`
}

// registerHooks subscribes the autoscaler's webhook endpoints synchronously to
// application creation and update: the resource abstractor sends the
// application document and waits for it to come back before storing it.
// Hooks are stored by the resource abstractor and outlive restarts, so an
// existing hook with the same name is updated instead of duplicated.
func registerHooks() error {
	self, err := autoscalerAddr()
	if err != nil {
		return err
	}
	wanted := []hook{
		{
			HookName:   "autoscaler_application_created",
			WebhookURL: self + appCreatePath,
			Entity:     "applications",
			Events:     []string{"pre_create"},
		},
		{
			HookName:   "autoscaler_application_updated",
			WebhookURL: self + appUpdatePath,
			Entity:     "applications",
			Events:     []string{"pre_update"},
		},
	}

	var existing []hook
	if err := callResourceAbstractor(http.MethodGet, "/api/v1/hooks/", nil, &existing, http.StatusOK); err != nil {
		return fmt.Errorf("could not list hooks: %w", err)
	}
	ids := make(map[string]string, len(existing))
	for _, h := range existing {
		ids[h.HookName] = h.ID
	}

	for _, h := range wanted {
		if id, ok := ids[h.HookName]; ok {
			err = callResourceAbstractor(http.MethodPatch, "/api/v1/hooks/"+url.PathEscape(id), h, nil, http.StatusOK)
		} else {
			err = callResourceAbstractor(http.MethodPost, "/api/v1/hooks/", h, nil, http.StatusCreated)
		}
		if err != nil {
			return fmt.Errorf("could not register hook %s: %w", h.HookName, err)
		}
	}
	return nil
}
