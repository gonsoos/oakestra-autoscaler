// Package systemmanager is a client for the scaling API of Oakestra's System
// Manager.
//
// The System Manager only scales services of applications the logged-in user
// owns, and answers 200 even when it ignores a request, so callers verify the
// effect through the service's instance list.
package systemmanager

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"gonsoos/oakestra-autoscaler/internal/env"
)

// Client scales service instances through the System Manager.
type Client struct {
	baseURL            string
	username, password string
	httpClient         *http.Client

	mu    sync.Mutex
	token string
}

// New returns a client for the System Manager at baseURL that logs in with
// the given credentials.
func New(baseURL, username, password string) *Client {
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		username:   username,
		password:   password,
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
}

// FromEnv returns a client for the System Manager at
// SYSTEM_MANAGER_URL:SYSTEM_MANAGER_PORT that logs in as SYSTEM_MANAGER_USER
// with SYSTEM_MANAGER_PASSWORD, both "Admin" by default.
func FromEnv() (*Client, error) {
	addr, err := env.Addr("SYSTEM_MANAGER_URL", "SYSTEM_MANAGER_PORT")
	if err != nil {
		return nil, err
	}
	return New(addr,
		env.String("SYSTEM_MANAGER_USER", "Admin"),
		env.String("SYSTEM_MANAGER_PASSWORD", "Admin"),
	), nil
}

// ScaleUp asks the System Manager to deploy one more instance of the service.
// Oakestra's scheduler picks the cluster.
func (c *Client) ScaleUp(ctx context.Context, serviceID string) error {
	return c.authorized(ctx, http.MethodPost, "/api/service/"+url.PathEscape(serviceID)+"/instance")
}

// ScaleDown asks the System Manager to remove the given instance of the service.
func (c *Client) ScaleDown(ctx context.Context, serviceID string, instanceNumber int) error {
	// The System Manager removes all instances for a negative number.
	if instanceNumber < 0 {
		return fmt.Errorf("refusing to remove instance %d of service %s: a negative number removes all instances",
			instanceNumber, serviceID)
	}
	return c.authorized(ctx, http.MethodDelete,
		"/api/service/"+url.PathEscape(serviceID)+"/instance/"+strconv.Itoa(instanceNumber))
}

// authorized sends a request with the access token, logging in first if there
// is none and again once if the token was rejected, e.g. because it expired.
func (c *Client) authorized(ctx context.Context, method, path string) error {
	for attempt := 0; ; attempt++ {
		token, err := c.currentToken(ctx, attempt > 0)
		if err != nil {
			return err
		}

		req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := c.httpClient.Do(req)
		if err != nil {
			return fmt.Errorf("%s %s: %w", method, path, err)
		}
		resp.Body.Close()

		switch {
		case resp.StatusCode == http.StatusUnauthorized && attempt == 0:
			continue
		case resp.StatusCode != http.StatusOK:
			return fmt.Errorf("%s %s: unexpected status %s", method, path, resp.Status)
		}
		return nil
	}
}

// currentToken returns the access token, logging in if there is none or
// renew is set.
func (c *Client) currentToken(ctx context.Context, renew bool) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && !renew {
		return c.token, nil
	}

	body, _ := json.Marshal(map[string]string{"username": c.username, "password": c.password})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/auth/login", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("could not log in to the System Manager: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("could not log in to the System Manager as %s: %s", c.username, resp.Status)
	}

	var login struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&login); err != nil || login.Token == "" {
		return "", fmt.Errorf("could not log in to the System Manager: no token in response (%v)", err)
	}
	c.token = login.Token
	return c.token, nil
}
