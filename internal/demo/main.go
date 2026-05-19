package main

import (
	"fmt"
	"log"
	"time"

	"custom-email-protocol/pkg/client"
	"custom-email-protocol/pkg/protocol"
	"custom-email-protocol/pkg/server"
	"custom-email-protocol/pkg/storage"
)

func main() {
	// Initialize storage
	store := storage.NewMemoryStorage()

	// Create default users
	store.CreateUser("alice", "localhost")
	store.CreateUser("bob", "localhost")
	store.CreateUser("charlie", "localhost")

	// Start server
	srv := server.New(":8025", "localhost", store)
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
	fmt.Println("Sending test emails...")

	cli := client.New()

	// Send email from alice to bob
	if err := cli.SendEmail("localhost:8025", "alice@localhost", "bob@localhost",
		"Hello Bob", "This is a test message from Alice!"); err != nil {
		log.Printf("Failed to send email: %v", err)
	}

	// Send email from bob to alice
	if err := cli.SendEmail("localhost:8025", "bob@localhost", "alice@localhost",
		"Re: Hello Bob", "Hi Alice! Thanks for your message."); err != nil {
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
		fmt.Printf("   Body: %s\n\n", email.Body)
	}

	fmt.Println("--- Alice's Inbox ---")
	emails = store.GetEmails("alice", "localhost")
	for i, email := range emails {
		fmt.Printf("%d. From: %s, Subject: %s, Time: %s\n",
			i+1, email.From, email.Subject, email.Time.Format("2006-01-02 15:04:05"))
		fmt.Printf("   Body: %s\n\n", email.Body)
	}

	// Keep server running for a bit then exit
	fmt.Println("Server is running... demo will exit in 5 seconds")
	time.Sleep(5 * time.Second)
}
