// Package env reads the plugin's settings from environment variables.
package env

import (
	"fmt"
	"os"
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
