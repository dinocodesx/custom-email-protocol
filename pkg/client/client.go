package client

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"

	"custom-email-protocol/pkg/pow"
	"custom-email-protocol/pkg/protocol"
)

// Client represents an email client
type Client struct {
	proofWork *pow.ProofOfWork
}

// New creates a new client instance
func New() *Client {
	return &Client{
		proofWork: pow.New(2),
	}
}

// SendEmail sends an email through the protocol
func (c *Client) SendEmail(serverAddr, from, to, subject, body string) error {
	conn, err := net.Dial("tcp", serverAddr)
	if err != nil {
		return fmt.Errorf("failed to connect: %v", err)
	}
	defer conn.Close()

	reader := bufio.NewReader(conn)

	// Step 1: Send HELLO
	if err := protocol.SendMessage(conn, protocol.Message{
		Type:     protocol.HELLO,
		Protocol: protocol.Version,
		ServerID: from,
	}); err != nil {
		return err
	}

	// Read response
	if err := c.expectOK(reader, "HELLO"); err != nil {
		return err
	}

	// Step 2: Send MAIL_FROM
	if err := protocol.SendMessage(conn, protocol.Message{
		Type:    protocol.MAIL_FROM,
		Address: from,
	}); err != nil {
		return err
	}

	if err := c.expectOK(reader, "MAIL_FROM"); err != nil {
		return err
	}

	// Step 3: Generate proof of work and send MAIL_TO
	proofWork := c.proofWork.Generate(to)
	if proofWork == "" {
		return fmt.Errorf("failed to generate proof of work")
	}

	if err := protocol.SendMessage(conn, protocol.Message{
		Type:      protocol.MAIL_TO,
		Address:   to,
		ProofWork: proofWork,
	}); err != nil {
		return err
	}

	if err := c.expectOK(reader, "MAIL_TO"); err != nil {
		return err
	}

	// Step 4: Send DATA
	if err := protocol.SendMessage(conn, protocol.Message{Type: protocol.DATA}); err != nil {
		return err
	}

	if err := c.expectOK(reader, "DATA"); err != nil {
		return err
	}

	// Step 5: Send email content
	if err := protocol.SendMessage(conn, protocol.Message{
		Type:    protocol.EMAIL_CONTENT,
		Subject: subject,
		Body:    body,
	}); err != nil {
		return err
	}

	if err := c.expectOK(reader, "EMAIL_CONTENT"); err != nil {
		return err
	}

	// Step 6: End data
	if err := protocol.SendMessage(conn, protocol.Message{Type: protocol.END_DATA}); err != nil {
		return err
	}

	line, err := reader.ReadString('\n')
	if err != nil {
		return fmt.Errorf("failed to read END_DATA response: %v", err)
	}

	var response protocol.Message
	if err := json.Unmarshal([]byte(line), &response); err != nil {
		return fmt.Errorf("failed to unmarshal END_DATA response: %v", err)
	}

	if response.Type != protocol.OK {
		return fmt.Errorf("END_DATA failed: %s (code: %d)", response.Message, response.Code)
	}

	return nil
}

// expectOK reads a response and expects an OK message
func (c *Client) expectOK(reader *bufio.Reader, step string) error {
	line, err := reader.ReadString('\n')
	if err != nil {
		return fmt.Errorf("%s: failed to read response: %v", step, err)
	}

	var response protocol.Message
	if err := json.Unmarshal([]byte(line), &response); err != nil {
		return fmt.Errorf("%s: failed to unmarshal response: %v", step, err)
	}

	if response.Type != protocol.OK {
		return fmt.Errorf("%s failed: %s (code: %d)", step, response.Message, response.Code)
	}
	return nil
}
