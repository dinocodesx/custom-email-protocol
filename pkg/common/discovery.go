package common

import (
	"fmt"
	"net"
)

// LookupServer finds the CEMP server for a given domain.
// In a real implementation, this would look up SRV or MX records.
// For this prototype, we simulate a lookup.
func LookupServer(domain string) (string, error) {
	// Real-world logic would be something like:
	// _, addrs, err := net.LookupSRV("cemp", "tcp", domain)
	// if err == nil && len(addrs) > 0 {
	//     return fmt.Sprintf("%s:%d", addrs[0].Target, addrs[0].Port), nil
	// }

	// Fallback/Simulation:
	if domain == "localhost" {
		return "localhost:8025", nil
	}

	// For any other domain, we try to resolve the domain directly on default port
	_, err := net.LookupHost(domain)
	if err != nil {
		return "", fmt.Errorf("could not resolve domain %s: %v", domain, err)
	}

	return fmt.Sprintf("%s:8025", domain), nil
}
