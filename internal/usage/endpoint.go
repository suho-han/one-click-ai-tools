package usage

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"sync"
)

// devEndpointsEnv must be set to a true value before any endpoint override
// environment variable is used.
const devEndpointsEnv = "OCT_DEV_ENDPOINTS"

var endpointWarnings sync.Map

// endpointOverride returns the endpoint named by a development environment
// variable, or "" to use the provider's own. Overrides need devEndpointsEnv,
// and must be https or point at this machine.
func endpointOverride(name string) string {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return ""
	}
	reason := ""
	if !isTruthy(os.Getenv(devEndpointsEnv)) {
		reason = "set " + devEndpointsEnv + "=1 to use it"
	} else if !allowedEndpoint(raw) {
		reason = "it must be an https URL or a loopback address"
	}
	if reason == "" {
		return raw
	}
	if _, warned := endpointWarnings.LoadOrStore(name, true); !warned {
		fmt.Fprintf(os.Stderr, "[oct] ignoring %s: %s\n", name, reason)
	}
	return ""
}

func allowedEndpoint(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return true
	case "http":
		ip := net.ParseIP(u.Hostname())
		return strings.EqualFold(u.Hostname(), "localhost") || ip != nil && ip.IsLoopback()
	}
	return false
}
