package common

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// EmailAddress represents a parsed email address
type EmailAddress struct {
	Username string
	Domain   string
	Port     int
}

// String returns the string representation of the email address
func (ea *EmailAddress) String() string {
	if ea.Port > 0 {
		return fmt.Sprintf("%s@%s:%d", ea.Username, ea.Domain, ea.Port)
	}
	return fmt.Sprintf("%s@%s", ea.Username, ea.Domain)
}

// ParseEmailAddress parses custom email address format: username@domain:port or username#domain:port
func ParseEmailAddress(addr string) (*EmailAddress, error) {
	// Support both @ and # separators for flexibility
	re := regexp.MustCompile(`^([a-zA-Z0-9_\-\.]+)[@#]([^:]+)(?::(\d+))?$`)
	matches := re.FindStringSubmatch(addr)

	if len(matches) < 3 {
		return nil, fmt.Errorf("invalid email address format: %s", addr)
	}

	ea := &EmailAddress{
		Username: strings.ToLower(matches[1]),
		Domain:   strings.ToLower(matches[2]),
	}

	if len(matches) > 3 && matches[3] != "" {
		port, err := strconv.Atoi(matches[3])
		if err != nil {
			return nil, fmt.Errorf("invalid port number: %s", matches[3])
		}
		ea.Port = port
	}

	return ea, nil
}
