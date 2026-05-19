package server

import (
	"bufio"
	"crypto/tls"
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
	tlsConfig *tls.Config
}

// New creates a new server instance
func New(address, domain string, store storage.Storage, tlsConfig *tls.Config) *Server {
	return &Server{
		address:   address,
		domain:    domain,
		storage:   store,
		proofWork: pow.New(2), // Require 2 leading zeros
		tlsConfig: tlsConfig,
	}
}

// Start starts the server and listens for incoming connections
func (s *Server) Start() error {
	var listener net.Listener
	var err error

	if s.tlsConfig != nil {
		listener, err = tls.Listen("tcp", s.address, s.tlsConfig)
	} else {
		listener, err = net.Listen("tcp", s.address)
	}

	if err != nil {
		return fmt.Errorf("failed to start server: %v", err)
	}
	defer listener.Close()

	mode := "plain-text"
	if s.tlsConfig != nil {
		mode = "TLS"
	}
	log.Printf("Server listening on %s for domain %s (Mode: %s)", s.address, s.domain, mode)

	// Start relay worker
	go s.relayWorker()

	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Printf("Failed to accept connection: %v", err)
			continue
		}

		go s.handleConnection(conn)
	}
}

// ConnectionState maintains the state of a protocol session
type serverConnectionState struct {
	protocol.ConnectionState
	Attachments   map[string]string
	EncryptedKey  string
	IV            string
	Authenticated bool
	User          *storage.User
}

// handleConnection handles an individual client connection
func (s *Server) handleConnection(conn net.Conn) {
	defer conn.Close()

	state := &serverConnectionState{}
	state.Step = "HELLO"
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
func (s *Server) handleMessage(conn net.Conn, msg *protocol.Message, state *serverConnectionState) bool {
	switch state.Step {
	case "HELLO":
		return s.handleHello(conn, msg, &state.ConnectionState)
	case "AUTH":
		return s.handleAuth(conn, msg, state)
	case "MAIL_FROM":
		return s.handleMailFrom(conn, msg, &state.ConnectionState)
	case "MAIL_TO":
		return s.handleMailTo(conn, msg, state)
	case "GET_KEY":
		return s.handleGetKey(conn, msg, &state.ConnectionState)
	case "DATA":
		return s.handleData(conn, msg, &state.ConnectionState)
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
	state.Step = "AUTH"

	return protocol.SendMessage(conn, protocol.Message{
		Type:     protocol.OK,
		Protocol: protocol.Version,
	}) == nil
}

func (s *Server) handleAuth(conn net.Conn, msg *protocol.Message, state *serverConnectionState) bool {
	if msg.Type != protocol.AUTH {
		protocol.SendError(conn, "Expected AUTH", 401)
		return false
	}

	addr, err := common.ParseEmailAddress(msg.Address)
	if err != nil {
		protocol.SendError(conn, "Invalid authentication address", 400)
		return false
	}

	user, err := s.storage.Authenticate(addr.Username, addr.Domain, msg.Password)
	if err != nil {
		// For server-to-server relay, we might allow non-authenticated inbound mail
		// if the recipient is local. But for this protocol, we'll assume a "server" account exists.
		protocol.SendError(conn, "Authentication failed", 401)
		return false
	}

	state.Authenticated = true
	state.User = user
	state.Step = "MAIL_FROM"

	return protocol.SendMessage(conn, protocol.Message{
		Type:    protocol.OK,
		Message: "Authentication successful",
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

func (s *Server) handleMailTo(conn net.Conn, msg *protocol.Message, state *serverConnectionState) bool {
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
		// Relay: requires authenticated local user
		if !state.Authenticated {
			protocol.SendError(conn, "Relay denied: authentication required for remote domains", 451)
			return false
		}
	} else {
		// Local: verify user exists
		if !s.storage.UserExists(toAddr.Username, toAddr.Domain) {
			protocol.SendError(conn, "Recipient user not found", 550)
			return false
		}
	}

	// Verify proof of work
	if !s.proofWork.Verify(msg.ProofWork, msg.Address) {
		protocol.SendError(conn, "Invalid or insufficient proof of work", 429)
		return false
	}

	state.To = msg.Address
	state.ProofWork = msg.ProofWork
	state.Step = "GET_KEY"

	return protocol.SendMessage(conn, protocol.Message{Type: protocol.OK}) == nil
}

func (s *Server) handleGetKey(conn net.Conn, msg *protocol.Message, state *protocol.ConnectionState) bool {
	if msg.Type == protocol.DATA {
		return s.handleData(conn, msg, state)
	}

	if msg.Type != protocol.GET_KEY {
		protocol.SendError(conn, "Expected GET_KEY or DATA", 400)
		return false
	}

	addr, err := common.ParseEmailAddress(msg.Address)
	if err != nil {
		protocol.SendError(conn, "Invalid address format", 400)
		return false
	}

	user, err := s.storage.GetUser(addr.Username, addr.Domain)
	if err != nil {
		protocol.SendError(conn, "User not found", 404)
		return false
	}

	state.Step = "DATA"

	return protocol.SendMessage(conn, protocol.Message{
		Type:      protocol.PUB_KEY,
		PublicKey: user.PublicKey,
	}) == nil
}

func (s *Server) handleData(conn net.Conn, msg *protocol.Message, state *protocol.ConnectionState) bool {
	if msg.Type != protocol.DATA {
		protocol.SendError(conn, "Expected DATA", 400)
		return false
	}

	state.Step = "RECEIVING_DATA"
	return protocol.SendMessage(conn, protocol.Message{Type: protocol.OK}) == nil
}

func (s *Server) handleReceivingData(conn net.Conn, msg *protocol.Message, state *serverConnectionState) bool {
	if msg.Type == protocol.START_DATA {
		state.Subject = msg.Subject
		state.Attachments = msg.Attachments
		state.EncryptedKey = msg.EncryptedKey
		state.IV = msg.IV
		state.Body = ""

		return protocol.SendMessage(conn, protocol.Message{
			Type:    protocol.OK,
			Message: "Ready for data chunks",
		}) == nil

	} else if msg.Type == protocol.DATA_CHUNK {
		state.Body += msg.Body
		return protocol.SendMessage(conn, protocol.Message{Type: protocol.OK}) == nil

	} else if msg.Type == protocol.END_DATA {
		if err := s.processEmail(state); err != nil {
			protocol.SendError(conn, fmt.Sprintf("Failed to process email: %v", err), 500)
			return false
		}

		protocol.SendMessage(conn, protocol.Message{
			Type:    protocol.OK,
			Message: "Email processed",
		})

		log.Printf("Email processed: %s -> %s: %s", state.From, state.To, state.Subject)
		return false

	} else {
		protocol.SendError(conn, "Expected START_DATA, DATA_CHUNK, or END_DATA", 400)
		return false
	}
}

func (s *Server) processEmail(state *serverConnectionState) error {
	email := storage.Email{
		ID:           fmt.Sprintf("%d", time.Now().UnixNano()),
		From:         state.From,
		To:           state.To,
		Subject:      state.Subject,
		Body:         state.Body,
		Attachments:  state.Attachments,
		EncryptedKey: state.EncryptedKey,
		IV:           state.IV,
		Time:         time.Now(),
		Status:       "received",
	}

	toAddr, _ := common.ParseEmailAddress(email.To)
	if toAddr.Domain == s.domain {
		email.Status = "delivered"
		return s.storage.StoreEmail(email)
	}

	email.Status = "queued"
	return s.storage.Enqueue(email)
}

func (s *Server) relayWorker() {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		queued, err := s.storage.PollQueue(10)
		if err != nil {
			continue
		}

		for _, item := range queued {
			log.Printf("Relay worker: sending %s to %s", item.Email.ID, item.Email.To)
			
			// Simulate sending
			// In a real system, we'd use a Client to send it to the remote server.
			// To keep the demo simple and self-contained, we'll just "deliver" it 
			// if the domain is localhost (even if it's a different port in the future).
			
			// For now, mark as delivered to clean up the queue
			s.storage.Dequeue(item.ID)
		}
	}
}
