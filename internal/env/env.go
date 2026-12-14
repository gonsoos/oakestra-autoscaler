// Package env reads the plugin's settings from environment variables.
package env

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Addr builds an http base URL from a host and a port env var.
func Addr(hostVar, portVar string) (string, error) {
	host := os.Getenv(hostVar)
	port := os.Getenv(portVar)
	if host == "" || port == "" {
		return "", fmt.Errorf("%s and %s must be set", hostVar, portVar)
	}
	return fmt.Sprintf("http://%s:%s", host, port), nil
}

// String returns env var name, or def if it is unset.
func String(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

// Duration returns the duration in env var name, e.g. "30s", or def if it is unset.
func Duration(name string, def time.Duration) (time.Duration, error) {
	v := os.Getenv(name)
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", name, err)
	}
	if d <= 0 {
		return 0, fmt.Errorf("%s must be positive, got %s", name, v)
	}
	return d, nil
}

// Int returns the integer in env var name, or def if it is unset.
func Int(name string, def int) (int, error) {
	v := os.Getenv(name)
	if v == "" {
		return def, nil
	}
	i, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", name, err)
	}
	return i, nil
}
