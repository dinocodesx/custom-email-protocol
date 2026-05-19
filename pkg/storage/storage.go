package storage

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"custom-email-protocol/pkg/common"
)

var (
	ErrUserNotFound    = errors.New("user not found")
	ErrInvalidAddress  = errors.New("invalid address")
	ErrUserAlreadyExists = errors.New("user already exists")
)

// Email represents an email message
type Email struct {
	ID          string            `json:"id"`
	From        string            `json:"from"`
	To          string            `json:"to"`
	Subject     string            `json:"subject"`
	Body        string            `json:"body"`
	Attachments map[string]string `json:"attachments,omitempty"`
	Time        time.Time         `json:"time"`
	Status      string            `json:"status"`
}

// User represents a user account
type User struct {
	Username  string
	Domain    string
	PublicKey string
	Created   time.Time
}

// Storage interface defines the storage operations
type Storage interface {
	CreateUser(username, domain, publicKey string) error
	UserExists(username, domain string) bool
	GetUser(username, domain string) (*User, error)
	StoreEmail(email Email) error
	GetEmails(username, domain string) []Email
}

// MemoryStorage implements Storage interface with in-memory storage
type MemoryStorage struct {
	users  map[string]map[string]*User
	emails map[string][]Email
	mutex  sync.RWMutex
}

// NewMemoryStorage creates a new in-memory storage instance
func NewMemoryStorage() *MemoryStorage {
	return &MemoryStorage{
		users:  make(map[string]map[string]*User),
		emails: make(map[string][]Email),
	}
}

// CreateUser creates a new user
func (ms *MemoryStorage) CreateUser(username, domain, publicKey string) error {
	ms.mutex.Lock()
	defer ms.mutex.Unlock()

	if ms.users[domain] == nil {
		ms.users[domain] = make(map[string]*User)
	}

	if _, exists := ms.users[domain][username]; exists {
		return ErrUserAlreadyExists
	}

	ms.users[domain][username] = &User{
		Username:  username,
		Domain:    domain,
		PublicKey: publicKey,
		Created:   time.Now(),
	}

	return nil
}

// UserExists checks if a user exists
func (ms *MemoryStorage) UserExists(username, domain string) bool {
	ms.mutex.RLock()
	defer ms.mutex.RUnlock()

	if domainUsers, exists := ms.users[domain]; exists {
		_, userExists := domainUsers[username]
		return userExists
	}
	return false
}

// GetUser retrieves a user
func (ms *MemoryStorage) GetUser(username, domain string) (*User, error) {
	ms.mutex.RLock()
	defer ms.mutex.RUnlock()

	if domainUsers, exists := ms.users[domain]; exists {
		if user, userExists := domainUsers[username]; userExists {
			return user, nil
		}
	}
	return nil, ErrUserNotFound
}

// StoreEmail stores an email
func (ms *MemoryStorage) StoreEmail(email Email) error {
	toAddr, err := common.ParseEmailAddress(email.To)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidAddress, err)
	}

	ms.mutex.Lock()
	defer ms.mutex.Unlock()

	key := fmt.Sprintf("%s@%s", toAddr.Username, toAddr.Domain)
	ms.emails[key] = append(ms.emails[key], email)

	return nil
}

// GetEmails retrieves emails for a user
func (ms *MemoryStorage) GetEmails(username, domain string) []Email {
	ms.mutex.RLock()
	defer ms.mutex.RUnlock()

	key := fmt.Sprintf("%s@%s", username, domain)
	
	// Return a copy to avoid race conditions when reading the returned slice
	emails := ms.emails[key]
	copyEmails := make([]Email, len(emails))
	copy(copyEmails, emails)
	
	return copyEmails
}
