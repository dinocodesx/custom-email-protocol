package main

import (
	"crypto/tls"
	"fmt"
	"log"
	"os"
	"time"

	"custom-email-protocol/pkg/client"
	"custom-email-protocol/pkg/common"
	"custom-email-protocol/pkg/protocol"
	"custom-email-protocol/pkg/server"
	"custom-email-protocol/pkg/storage"
)

func main() {
	// Initialize storage
	dbPath := "demo.db"
	os.Remove(dbPath) // Clean start for demo
	store, err := storage.NewSQLiteStorage(dbPath)
	if err != nil {
		log.Fatal("Failed to initialize SQLite storage:", err)
	}
	defer store.Close()

	// Generate TLS config for server
	serverTLS, err := GenerateSelfSignedCert()
	if err != nil {
		log.Fatal("Failed to generate server TLS cert:", err)
	}

	// Create default users with real RSA keys
	users := []string{"alice", "bob", "charlie"}
	userPrivKeys := make(map[string]string)

	for _, name := range users {
		pub, priv, _ := common.GenerateKeyPair(2048)
		store.CreateUser(name, "localhost", "password123", pub, priv)
		userPrivKeys[name] = priv
	}

	// Start server with TLS
	srv := server.New(":8025", "localhost", store, serverTLS)
	go func() {
		if err := srv.Start(); err != nil {
			log.Fatal("Failed to start server:", err)
		}
	}()

	log.Println("Custom Email Protocol Server started on :8025")
	log.Println("Protocol:", protocol.Version)
	log.Println("Available users: alice, bob, charlie (Password: password123)")

	// Wait a moment for server to start
	time.Sleep(100 * time.Millisecond)

	// Demo: Send some test emails
	fmt.Println("Sending test emails via TLS + E2EE...")

	// Client TLS config (skip verification for self-signed certs)
	clientTLS := &tls.Config{InsecureSkipVerify: true}
	cli := client.New(clientTLS)

	// Send email from alice to bob (automatic discovery)
	attachments := map[string]string{
		"hello.txt": "SGVsbG8gZnJvbSBhbiBhdHRhY2htZW50IQ==", // "Hello from an attachment!" in base64
	}
	if err := cli.SendEmail("", "alice@localhost", "bob@localhost",
		"Hello Bob", "This is a PRIVATE message from Alice!", "password123", attachments); err != nil {
		log.Printf("Failed to send email: %v", err)
	}

	// Send email from bob to alice (automatic discovery)
	if err := cli.SendEmail("", "bob@localhost", "alice@localhost",
		"Re: Hello Bob", "Hi Alice! I received your encrypted message.", "password123", nil); err != nil {
		log.Printf("Failed to send email: %v", err)
	}

	// Wait a moment for emails to be processed
	time.Sleep(100 * time.Millisecond)

	// List emails
	fmt.Println("\n--- Bob's Inbox (Decrypted) ---")
	displayInbox(store, "bob", "localhost", userPrivKeys["bob"])

	fmt.Println("--- Alice's Inbox (Decrypted) ---")
	displayInbox(store, "alice", "localhost", userPrivKeys["alice"])

	// Keep server running for a bit then exit
	fmt.Println("Server is running... demo will exit in 5 seconds")
	time.Sleep(5 * time.Second)
}

func displayInbox(store storage.Storage, username, domain, privKey string) {
	emails := store.GetEmails(username, domain)
	for i, email := range emails {
		fmt.Printf("%d. From: %s, Subject: %s, Time: %s\n",
			i+1, email.From, email.Subject, email.Time.Format("2006-01-02 15:04:05"))

		body := email.Body
		if email.EncryptedKey != "" {
			// Try to decrypt
			aesKey, err := common.DecryptWithPrivateKey(email.EncryptedKey, privKey)
			if err == nil {
				decrypted, err := common.DecryptAES(email.Body, aesKey, email.IV)
				if err == nil {
					body = string(decrypted)
					fmt.Printf("   [DECRYPTED] Body: %s\n", body)
				} else {
					fmt.Printf("   [DECRYPTION FAILED (AES)]: %v\n", err)
				}
			} else {
				fmt.Printf("   [DECRYPTION FAILED (RSA)]: %v\n", err)
			}
		} else {
			fmt.Printf("   Body: %s\n", body)
		}

		if len(email.Attachments) > 0 {
			fmt.Printf("   Attachments: ")
			for name := range email.Attachments {
				fmt.Printf("%s ", name)
			}
			fmt.Println()
		}
		fmt.Println()
	}
}
