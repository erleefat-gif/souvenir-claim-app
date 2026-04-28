package netutil

import (
	"fmt"
	"log"
	"net"
	"strconv"
)

// ListenWithFallback attempts to listen on the given host and port.
// If the port is already in use, it will increment the port number and try again,
// up to a maximum of 10 attempts.
// It returns the listener and the actual address (host:port) that was successfully bound.
func ListenWithFallback(host, startPortStr string) (net.Listener, string, error) {
	startPort, err := strconv.Atoi(startPortStr)
	if err != nil {
		return nil, "", fmt.Errorf("invalid port format: %w", err)
	}

	maxAttempts := 10
	for i := 0; i < maxAttempts; i++ {
		port := startPort + i
		addr := fmt.Sprintf("%s:%d", host, port)
		
		listener, err := net.Listen("tcp", addr)
		if err == nil {
			if i > 0 {
				log.Printf("Warning: Port %d was in use, successfully fell back to port %d", startPort, port)
			}
			return listener, addr, nil
		}
		
		// Typically, the error for "address already in use" can be detected by checking the error message or type.
		// For simplicity and broad compatibility, we just retry on any error if it's within the limit.
		log.Printf("Attempt %d: Failed to listen on %s: %v", i+1, addr, err)
	}

	return nil, "", fmt.Errorf("failed to bind to any port between %d and %d", startPort, startPort+maxAttempts-1)
}
