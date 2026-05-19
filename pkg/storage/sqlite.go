package storage

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

// SQLiteStorage implements Storage interface with SQLite
type SQLiteStorage struct {
	db *sql.DB
}

// NewSQLiteStorage creates a new SQLite storage instance
func NewSQLiteStorage(dbPath string) (*SQLiteStorage, error) {
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %v", err)
	}

	s := &SQLiteStorage{db: db}
	if err := s.init(); err != nil {
		return nil, err
	}

	return s, nil
}

func (s *SQLiteStorage) init() error {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS users (
			username TEXT,
			domain TEXT,
			password_hash TEXT,
			public_key TEXT,
			private_key TEXT,
			created DATETIME,
			PRIMARY KEY (username, domain)
		)`,
		`CREATE TABLE IF NOT EXISTS emails (
			id TEXT PRIMARY KEY,
			sender TEXT,
			recipient TEXT,
			subject TEXT,
			body TEXT,
			attachments TEXT,
			encrypted_key TEXT,
			iv TEXT,
			time DATETIME,
			status TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS queue (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			email_id TEXT,
			attempts INTEGER DEFAULT 0,
			last_error TEXT,
			next_retry DATETIME
		)`,
	}

	for _, q := range queries {
		if _, err := s.db.Exec(q); err != nil {
			return fmt.Errorf("failed to initialize schema: %v", err)
		}
	}

	return nil
}

// CreateUser creates a new user
func (s *SQLiteStorage) CreateUser(username, domain, password, publicKey, privateKey string) error {
	query := `INSERT INTO users (username, domain, password_hash, public_key, private_key, created) VALUES (?, ?, ?, ?, ?, ?)`
	_, err := s.db.Exec(query, username, domain, password, publicKey, privateKey, time.Now())
	if err != nil {
		return ErrUserAlreadyExists
	}
	return nil
}

// UserExists checks if a user exists
func (s *SQLiteStorage) UserExists(username, domain string) bool {
	var count int
	query := `SELECT COUNT(*) FROM users WHERE username = ? AND domain = ?`
	err := s.db.QueryRow(query, username, domain).Scan(&count)
	return err == nil && count > 0
}

// GetUser retrieves a user
func (s *SQLiteStorage) GetUser(username, domain string) (*User, error) {
	var user User
	query := `SELECT username, domain, password_hash, public_key, private_key, created FROM users WHERE username = ? AND domain = ?`
	err := s.db.QueryRow(query, username, domain).Scan(&user.Username, &user.Domain, &user.PasswordHash, &user.PublicKey, &user.PrivateKey, &user.Created)
	if err == sql.ErrNoRows {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// Authenticate verifies user credentials
func (s *SQLiteStorage) Authenticate(username, domain, password string) (*User, error) {
	user, err := s.GetUser(username, domain)
	if err != nil {
		return nil, err
	}

	if user.PasswordHash != password {
		return nil, fmt.Errorf("invalid password")
	}

	return user, nil
}

// StoreEmail stores an email
func (s *SQLiteStorage) StoreEmail(email Email) error {
	attachmentsJSON, _ := json.Marshal(email.Attachments)

	query := `INSERT INTO emails (id, sender, recipient, subject, body, attachments, encrypted_key, iv, time, status) 
			  VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	_, err := s.db.Exec(query, email.ID, email.From, email.To, email.Subject, email.Body, 
		string(attachmentsJSON), email.EncryptedKey, email.IV, email.Time, email.Status)
	
	return err
}

// GetEmails retrieves emails for a user
func (s *SQLiteStorage) GetEmails(username, domain string) []Email {
	recipient := fmt.Sprintf("%s@%s", username, domain)
	query := `SELECT id, sender, recipient, subject, body, attachments, encrypted_key, iv, time, status 
			  FROM emails WHERE recipient = ? ORDER BY time DESC`
	
	rows, err := s.db.Query(query, recipient)
	if err != nil {
		return nil
	}
	defer rows.Close()

	var emails []Email
	for rows.Next() {
		var email Email
		var attachmentsJSON string
		err := rows.Scan(&email.ID, &email.From, &email.To, &email.Subject, &email.Body, 
			&attachmentsJSON, &email.EncryptedKey, &email.IV, &email.Time, &email.Status)
		if err != nil {
			continue
		}
		
		json.Unmarshal([]byte(attachmentsJSON), &email.Attachments)
		emails = append(emails, email)
	}

	return emails
}

// Queuing Implementation

func (s *SQLiteStorage) Enqueue(email Email) error {
	// First store in emails table if not exists
	s.StoreEmail(email)

	query := `INSERT INTO queue (email_id, next_retry) VALUES (?, ?)`
	_, err := s.db.Exec(query, email.ID, time.Now())
	return err
}

func (s *SQLiteStorage) Dequeue(id int) error {
	query := `DELETE FROM queue WHERE id = ?`
	_, err := s.db.Exec(query, id)
	return err
}

func (s *SQLiteStorage) UpdateQueue(id int, lastError string, nextRetry time.Time) error {
	query := `UPDATE queue SET last_error = ?, attempts = attempts + 1, next_retry = ? WHERE id = ?`
	_, err := s.db.Exec(query, lastError, nextRetry, id)
	return err
}

func (s *SQLiteStorage) PollQueue(limit int) ([]QueuedEmail, error) {
	query := `SELECT q.id, q.attempts, q.last_error, q.next_retry, 
			  e.id, e.sender, e.recipient, e.subject, e.body, e.attachments, e.encrypted_key, e.iv, e.time, e.status
			  FROM queue q JOIN emails e ON q.email_id = e.id
			  WHERE q.next_retry <= ? ORDER BY q.next_retry ASC LIMIT ?`
	
	rows, err := s.db.Query(query, time.Now(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []QueuedEmail
	for rows.Next() {
		var q QueuedEmail
		var e Email
		var attachmentsJSON string
		err := rows.Scan(&q.ID, &q.Attempts, &q.LastError, &q.NextRetry,
			&e.ID, &e.From, &e.To, &e.Subject, &e.Body, &attachmentsJSON, &e.EncryptedKey, &e.IV, &e.Time, &e.Status)
		if err != nil {
			continue
		}
		json.Unmarshal([]byte(attachmentsJSON), &e.Attachments)
		q.Email = e
		result = append(result, q)
	}
	return result, nil
}

// Close closes the database connection
func (s *SQLiteStorage) Close() error {
	return s.db.Close()
}
