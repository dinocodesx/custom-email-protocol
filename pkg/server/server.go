package server

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"strings"
	"time"

	"custom-email-protocol/pkg/common"
	"custom-email-protocol/pkg/pow"
	"custom-email-protocol/pkg/protocol"
	"custom-email-protocol/pkg/storage"
)

// Server represents the email server
type Server struct {
	address   string
	domain    string
	storage   storage.Storage
	proofWork *pow.ProofOfWork
}

// New creates a new server instance
func New(address, domain string, store storage.Storage) *Server {
	return &Server{
		address:   address,
		domain:    domain,
		storage:   store,
		proofWork: pow.New(2), // Require 2 leading zeros
	}
}

// Start starts the server and listens for incoming connections
func (s *Server) Start() error {
	listener, err := net.Listen("tcp", s.address)
	if err != nil {
		return fmt.Errorf("failed to start server: %v", err)
	}
	defer listener.Close()

	log.Printf("Server listening on %s for domain %s", s.address, s.domain)

	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Printf("Failed to accept connection: %v", err)
			continue
		}

		go s.handleConnection(conn)
	}
}

// handleConnection handles an individual client connection
func (s *Server) handleConnection(conn net.Conn) {
	defer conn.Close()

	state := &protocol.ConnectionState{Step: "HELLO"}
	reader := bufio.NewReader(conn)

	log.Printf("New connection from %s", conn.RemoteAddr())

	for {
		// Set read timeout
		conn.SetReadDeadline(time.Now().Add(30 * time.Second))

		line, err := reader.ReadString('\n')
		if err != nil {
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				log.Printf("Connection timed out: %s", conn.RemoteAddr())
			} else {
				log.Printf("Error reading from connection: %v", err)
			}
			return
		}

		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		if len(line) > protocol.MaxMessageSize {
			protocol.SendError(conn, "Message too large", 413)
			return
		}

		var msg protocol.Message
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			protocol.SendError(conn, "Invalid JSON format", 400)
			return
		}

		if !s.handleMessage(conn, &msg, state) {
			return
		}
	}
}

// handleMessage routes messages based on the current connection state
func (s *Server) handleMessage(conn net.Conn, msg *protocol.Message, state *protocol.ConnectionState) bool {
	switch state.Step {
	case "HELLO":
		return s.handleHello(conn, msg, state)
	case "MAIL_FROM":
		return s.handleMailFrom(conn, msg, state)
	case "MAIL_TO":
		return s.handleMailTo(conn, msg, state)
	case "DATA":
		return s.handleData(conn, msg, state)
	case "RECEIVING_DATA":
		return s.handleReceivingData(conn, msg, state)
	default:
		protocol.SendError(conn, fmt.Sprintf("Unknown state: %s", state.Step), 500)
		return false
	}
}

func (s *Server) handleHello(conn net.Conn, msg *protocol.Message, state *protocol.ConnectionState) bool {
	if msg.Type != protocol.HELLO {
		protocol.SendError(conn, "Expected HELLO", 400)
		return false
	}

	if msg.Protocol != protocol.Version {
		protocol.SendError(conn, fmt.Sprintf("Unsupported protocol version: %s", msg.Protocol), 400)
		return false
	}

	// Parse and validate server ID
	_, err := common.ParseEmailAddress(msg.ServerID)
	if err != nil {
		protocol.SendError(conn, "Invalid server ID format", 400)
		return false
	}

	state.From = msg.ServerID
	state.Step = "MAIL_FROM"

	return protocol.SendMessage(conn, protocol.Message{
		Type:     protocol.OK,
		Protocol: protocol.Version,
	}) == nil
}

func (s *Server) handleMailFrom(conn net.Conn, msg *protocol.Message, state *protocol.ConnectionState) bool {
	if msg.Type != protocol.MAIL_FROM {
		protocol.SendError(conn, "Expected MAIL_FROM", 400)
		return false
	}

	state.From = msg.Address
	state.Step = "MAIL_TO"

	return protocol.SendMessage(conn, protocol.Message{Type: protocol.OK}) == nil
}

func (s *Server) handleMailTo(conn net.Conn, msg *protocol.Message, state *protocol.ConnectionState) bool {
	if msg.Type != protocol.MAIL_TO {
		protocol.SendError(conn, "Expected MAIL_TO", 400)
		return false
	}

	// Parse recipient address
	toAddr, err := common.ParseEmailAddress(msg.Address)
	if err != nil {
		protocol.SendError(conn, "Invalid recipient address format", 400)
		return false
	}

	// Check if we handle this domain
	if toAddr.Domain != s.domain {
		protocol.SendError(conn, fmt.Sprintf("This server does not handle mail for %s", toAddr.Domain), 451)
		return false
	}

	// Verify user exists
	if !s.storage.UserExists(toAddr.Username, toAddr.Domain) {
		protocol.SendError(conn, "Recipient user not found", 550)
		return false
	}

	// Verify proof of work
	if !s.proofWork.Verify(msg.ProofWork, msg.Address) {
		protocol.SendError(conn, "Invalid or insufficient proof of work", 429)
		return false
	}

	state.To = msg.Address
	state.ProofWork = msg.ProofWork
	state.Step = "DATA"

	return protocol.SendMessage(conn, protocol.Message{Type: protocol.OK}) == nil
}

func (s *Server) handleData(conn net.Conn, msg *protocol.Message, state *protocol.ConnectionState) bool {
	if msg.Type != protocol.DATA {
		protocol.SendError(conn, "Expected DATA", 400)
		return false
	}

	state.Step = "RECEIVING_DATA"
	return protocol.SendMessage(conn, protocol.Message{Type: protocol.OK}) == nil
}

func (s *Server) handleReceivingData(conn net.Conn, msg *protocol.Message, state *protocol.ConnectionState) bool {
	if msg.Type == protocol.EMAIL_CONTENT {
		state.Subject = msg.Subject
		state.Body = msg.Body

		return protocol.SendMessage(conn, protocol.Message{
			Type:    protocol.OK,
			Message: "Email content received",
		}) == nil

	} else if msg.Type == protocol.END_DATA {
		// Process the email
		if err := s.processEmail(state); err != nil {
			protocol.SendError(conn, fmt.Sprintf("Failed to process email: %v", err), 500)
			return false
		}

		protocol.SendMessage(conn, protocol.Message{
			Type:    protocol.OK,
			Message: "Email processed successfully",
		})

		log.Printf("Email processed: %s -> %s: %s", state.From, state.To, state.Subject)
		return false // End connection

	} else {
		protocol.SendError(conn, "Expected EMAIL_CONTENT or END_DATA", 400)
		return false
	}
}

// processEmail processes and stores the email
func (s *Server) processEmail(state *protocol.ConnectionState) error {
	email := storage.Email{
		ID:      fmt.Sprintf("%d", time.Now().UnixNano()),
		From:    state.From,
		To:      state.To,
		Subject: state.Subject,
		Body:    state.Body,
		Time:    time.Now(),
		Status:  "delivered",
	}

	return s.storage.StoreEmail(email)
}
