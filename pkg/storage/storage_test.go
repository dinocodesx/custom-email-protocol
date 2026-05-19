package storage

import (
	"testing"
)

func TestMemoryStorage(t *testing.T) {
	ms := NewMemoryStorage()

	t.Run("CreateAndCheckUser", func(t *testing.T) {
		err := ms.CreateUser("alice", "localhost", "PUB-KEY")
		if err != nil {
			t.Errorf("Failed to create user: %v", err)
		}

		if !ms.UserExists("alice", "localhost") {
			t.Error("User should exist")
		}

		user, err := ms.GetUser("alice", "localhost")
		if err != nil {
			t.Errorf("Failed to get user: %v", err)
		}
		if user.PublicKey != "PUB-KEY" {
			t.Errorf("Expected PublicKey 'PUB-KEY', got %s", user.PublicKey)
		}

		if ms.UserExists("bob", "localhost") {
			t.Error("User bob should not exist")
		}
	})

	t.Run("DuplicateUser", func(t *testing.T) {
		err := ms.CreateUser("alice", "localhost", "OTHER-KEY")
		if err != ErrUserAlreadyExists {
			t.Errorf("Expected ErrUserAlreadyExists, got %v", err)
		}
	})

	t.Run("StoreAndRetrieveEmails", func(t *testing.T) {
		email := Email{
			ID:      "1",
			From:    "bob@localhost",
			To:      "alice@localhost",
			Subject: "Test",
			Body:    "Hello",
		}

		err := ms.StoreEmail(email)
		if err != nil {
			t.Errorf("Failed to store email: %v", err)
		}

		emails := ms.GetEmails("alice", "localhost")
		if len(emails) != 1 {
			t.Fatalf("Expected 1 email, got %d", len(emails))
		}

		if emails[0].Subject != "Test" {
			t.Errorf("Expected Subject 'Test', got %s", emails[0].Subject)
		}
	})
}
