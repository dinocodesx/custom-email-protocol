package common

import (
	"testing"
)

func TestParseEmailAddress(t *testing.T) {
	tests := []struct {
		addr     string
		username string
		domain   string
		port     int
		wantErr  bool
	}{
		{"alice@localhost", "alice", "localhost", 0, false},
		{"BOB#example.com:8025", "bob", "example.com", 8025, false},
		{"charlie@dev.local", "charlie", "dev.local", 0, false},
		{"invalid-addr", "", "", 0, true},
		{"@domain.com", "", "", 0, true},
		{"user@", "", "", 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.addr, func(t *testing.T) {
			ea, err := ParseEmailAddress(tt.addr)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseEmailAddress() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr {
				if ea.Username != tt.username {
					t.Errorf("Username = %v, want %v", ea.Username, tt.username)
				}
				if ea.Domain != tt.domain {
					t.Errorf("Domain = %v, want %v", ea.Domain, tt.domain)
				}
				if ea.Port != tt.port {
					t.Errorf("Port = %v, want %v", ea.Port, tt.port)
				}
			}
		})
	}
}

func TestEmailAddress_String(t *testing.T) {
	ea := &EmailAddress{Username: "alice", Domain: "localhost", Port: 8025}
	if ea.String() != "alice@localhost:8025" {
		t.Errorf("String() = %v, want alice@localhost:8025", ea.String())
	}

	eaNoPort := &EmailAddress{Username: "bob", Domain: "example.com"}
	if eaNoPort.String() != "bob@example.com" {
		t.Errorf("String() = %v, want bob@example.com", eaNoPort.String())
	}
}
