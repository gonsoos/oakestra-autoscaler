// Package resourceabstractor is a client for Oakestra's resource abstractor,
// at root or cluster level.
package resourceabstractor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"gonsoos/oakestra-autoscaler/internal/env"
)

// Client talks to one resource abstractor.
type Client struct {
	baseURL    string
	httpClient *http.Client
}

// New returns a client for the resource abstractor at baseURL, e.g. http://localhost:11011.
func New(baseURL string) *Client {
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
}

// FromEnv returns a client for the resource abstractor at
// RESOURCE_ABSTRACTOR_URL:RESOURCE_ABSTRACTOR_PORT, the env vars Oakestra's
// own services use.
func FromEnv() (*Client, error) {
	addr, err := env.Addr("RESOURCE_ABSTRACTOR_URL", "RESOURCE_ABSTRACTOR_PORT")
	if err != nil {
		return nil, err
	}
	return New(addr), nil
}

// errStatus is wrapped into errors for unexpected response statuses.
type errStatus int

func (e errStatus) Error() string { return http.StatusText(int(e)) }

// call sends body (if not nil) as JSON, expects status want and decodes the
// response into out (if not nil).
func (c *Client) call(ctx context.Context, method, path string, body, out any, want int) error {
	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("%s %s: could not encode body: %w", method, path, err)
		}
		reqBody = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reqBody)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != want {
		return fmt.Errorf("%s %s: unexpected status %s: %w", method, path, resp.Status, errStatus(resp.StatusCode))
	}
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return fmt.Errorf("%s %s: could not decode response: %w", method, path, err)
		}
	}
	return nil
}
