package client

import (
	"bufio"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"

	"custom-email-protocol/pkg/common"
	"custom-email-protocol/pkg/pow"
	"custom-email-protocol/pkg/protocol"
)

// Client represents an email client
type Client struct {
	proofWork *pow.ProofOfWork
	tlsConfig *tls.Config
}

// New creates a new client instance
func New(tlsConfig *tls.Config) *Client {
	return &Client{
		proofWork: pow.New(2),
		tlsConfig: tlsConfig,
	}
}

// SendEmail sends an email through the protocol
func (c *Client) SendEmail(serverAddr, from, to, subject, body, password string, attachments map[string]string) error {
	// Discover server if not provided
	if serverAddr == "" {
		toAddr, err := common.ParseEmailAddress(to)
		if err != nil {
			return err
		}
		
		serverAddr, err = common.LookupServer(toAddr.Domain)
		if err != nil {
			return fmt.Errorf("failed to discover server for %s: %v", toAddr.Domain, err)
		}
		fmt.Printf("Discovered server for %s: %s\n", toAddr.Domain, serverAddr)
	}

	var conn net.Conn
	var err error

	if c.tlsConfig != nil {
		conn, err = tls.Dial("tcp", serverAddr, c.tlsConfig)
	} else {
		conn, err = net.Dial("tcp", serverAddr)
	}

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

	// Step 1.5: AUTH
	if err := protocol.SendMessage(conn, protocol.Message{
		Type:     protocol.AUTH,
		Address:  from,
		Password: password,
	}); err != nil {
		return err
	}

	if err := c.expectOK(reader, "AUTH"); err != nil {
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

	// Step 3.5: Fetch Public Key
	pubKeyPEM, err := c.FetchPublicKey(conn, reader, to)
	if err != nil {
		return fmt.Errorf("failed to fetch public key: %v", err)
	}

	// Step 3.6: Perform End-to-End Encryption (E2EE)
	aesKey, err := common.GenerateAESKey()
	if err != nil {
		return err
	}

	encryptedBody, iv, err := common.EncryptAES([]byte(body), aesKey)
	if err != nil {
		return err
	}

	encryptedKey, err := common.EncryptWithPublicKey(aesKey, pubKeyPEM)
	if err != nil {
		return err
	}

	// Step 4: Send DATA
	if err := protocol.SendMessage(conn, protocol.Message{Type: protocol.DATA}); err != nil {
		return err
	}

	if err := c.expectOK(reader, "DATA"); err != nil {
		return err
	}

	// Step 5: Start Data (Metadata)
	if err := protocol.SendMessage(conn, protocol.Message{
		Type:         protocol.START_DATA,
		Subject:      subject,
		Attachments:  attachments,
		EncryptedKey: encryptedKey,
		IV:           iv,
	}); err != nil {
		return err
	}

	if err := c.expectOK(reader, "START_DATA"); err != nil {
		return err
	}

	// Step 5.5: Send Data Chunks (64KB each)
	chunkSize := 64 * 1024
	for i := 0; i < len(encryptedBody); i += chunkSize {
		end := i + chunkSize
		if end > len(encryptedBody) {
			end = len(encryptedBody)
		}
		
		if err := protocol.SendMessage(conn, protocol.Message{
			Type: protocol.DATA_CHUNK,
			Body: encryptedBody[i:end],
		}); err != nil {
			return err
		}

		if err := c.expectOK(reader, "DATA_CHUNK"); err != nil {
			return err
		}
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

// FetchPublicKey requests a user's public key from the server
func (c *Client) FetchPublicKey(conn net.Conn, reader *bufio.Reader, address string) (string, error) {
	if err := protocol.SendMessage(conn, protocol.Message{
		Type:    protocol.GET_KEY,
		Address: address,
	}); err != nil {
		return "", err
	}

	line, err := reader.ReadString('\n')
	if err != nil {
		return "", err
	}

	var response protocol.Message
	if err := json.Unmarshal([]byte(line), &response); err != nil {
		return "", err
	}

	if response.Type != protocol.PUB_KEY {
		return "", fmt.Errorf("expected PUB_KEY, got %s (message: %s)", response.Type, response.Message)
	}

	return response.PublicKey, nil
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
