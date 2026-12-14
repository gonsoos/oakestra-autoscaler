// Package env reads the plugin's settings from environment variables.
package env

import (
	"fmt"
	"os"
	"strconv"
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
