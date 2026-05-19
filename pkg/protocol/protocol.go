package protocol

import (
	"encoding/json"
	"net"
)

// Protocol constants
const (
	Version        = "CEMP/1.0"
	MaxMessageSize = 1024 * 1024 // 1MB
)

// Message types for our protocol
type MessageType string

const (
	HELLO         MessageType = "HELLO"
	MAIL_FROM     MessageType = "MAIL_FROM"
	MAIL_TO       MessageType = "MAIL_TO"
	GET_KEY       MessageType = "GET_KEY"
	PUB_KEY       MessageType = "PUB_KEY"
	DATA          MessageType = "DATA"
	EMAIL_CONTENT MessageType = "EMAIL_CONTENT"
	END_DATA      MessageType = "END_DATA"
	OK            MessageType = "OK"
	ERROR         MessageType = "ERROR"
)

// Message represents a protocol message
type Message struct {
	Type        MessageType       `json:"type"`
	Protocol    string            `json:"protocol,omitempty"`
	ServerID    string            `json:"server_id,omitempty"`
	Address     string            `json:"address,omitempty"`
	Subject     string            `json:"subject,omitempty"`
	Body        string            `json:"body,omitempty"`
	Attachments map[string]string `json:"attachments,omitempty"`
	ProofWork   string            `json:"proof_work,omitempty"`
	PublicKey   string            `json:"public_key,omitempty"`
	Message     string            `json:"message,omitempty"`
	Code        int               `json:"code,omitempty"`
}

// ConnectionState maintains the state of a protocol session
type ConnectionState struct {
	Step      string
	From      string
	To        string
	Subject   string
	Body      string
	ProofWork string
}

// SendMessage sends a JSON message over a network connection
func SendMessage(conn net.Conn, msg Message) error {
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}

	_, err = conn.Write(append(data, '\n'))
	return err
}

// SendError sends an error message over a network connection
func SendError(conn net.Conn, message string, code int) error {
	return SendMessage(conn, Message{
		Type:    ERROR,
		Message: message,
		Code:    code,
	})
}
