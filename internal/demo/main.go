package main

import (
	"crypto/tls"
	"fmt"
	"log"
	"os"
	"time"

	"custom-email-protocol/pkg/client"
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

	// Create default users with dummy public keys
	store.CreateUser("alice", "localhost", "ALICE-PUB-KEY-ABC-123")
	store.CreateUser("bob", "localhost", "BOB-PUB-KEY-XYZ-789")
	store.CreateUser("charlie", "localhost", "CHARLIE-PUB-KEY-QWE-456")

	// Start server with TLS
	srv := server.New(":8025", "localhost", store, serverTLS)
	go func() {
		if err := srv.Start(); err != nil {
			log.Fatal("Failed to start server:", err)
		}
	}()

	log.Println("Custom Email Protocol Server started on :8025")
	log.Println("Protocol:", protocol.Version)
	log.Println("Available users: alice@localhost, bob@localhost, charlie@localhost")

	// Wait a moment for server to start
	time.Sleep(100 * time.Millisecond)

	// Demo: Send some test emails
	fmt.Println("Sending test emails via TLS...")

	// Client TLS config (skip verification for self-signed certs)
	clientTLS := &tls.Config{InsecureSkipVerify: true}
	cli := client.New(clientTLS)

	// Send email from alice to bob (automatic discovery)
	attachments := map[string]string{
		"hello.txt": "SGVsbG8gZnJvbSBhbiBhdHRhY2htZW50IQ==", // "Hello from an attachment!" in base64
	}
	if err := cli.SendEmail("", "alice@localhost", "bob@localhost",
		"Hello Bob", "This is a test message from Alice!", attachments); err != nil {
		log.Printf("Failed to send email: %v", err)
	}

	// Send email from bob to alice (automatic discovery)
	if err := cli.SendEmail("", "bob@localhost", "alice@localhost",
		"Re: Hello Bob", "Hi Alice! Thanks for your message.", nil); err != nil {
		log.Printf("Failed to send email: %v", err)
	}

	// Wait a moment for emails to be processed
	time.Sleep(100 * time.Millisecond)

	// List emails
	fmt.Println("\n--- Bob's Inbox ---")
	emails := store.GetEmails("bob", "localhost")
	for i, email := range emails {
		fmt.Printf("%d. From: %s, Subject: %s, Time: %s\n",
			i+1, email.From, email.Subject, email.Time.Format("2006-01-02 15:04:05"))
		fmt.Printf("   Body: %s\n", email.Body)
		if len(email.Attachments) > 0 {
			fmt.Printf("   Attachments: ")
			for name := range email.Attachments {
				fmt.Printf("%s ", name)
			}
			fmt.Println()
		}
		fmt.Println()
	}

	fmt.Println("--- Alice's Inbox ---")
	emails = store.GetEmails("alice", "localhost")
	for i, email := range emails {
		fmt.Printf("%d. From: %s, Subject: %s, Time: %s\n",
			i+1, email.From, email.Subject, email.Time.Format("2006-01-02 15:04:05"))
		fmt.Printf("   Body: %s\n", email.Body)
		if len(email.Attachments) > 0 {
			fmt.Printf("   Attachments: ")
			for name := range email.Attachments {
				fmt.Printf("%s ", name)
			}
			fmt.Println()
		}
		fmt.Println()
	}

	// Keep server running for a bit then exit
	fmt.Println("Server is running... demo will exit in 5 seconds")
	time.Sleep(5 * time.Second)
}
