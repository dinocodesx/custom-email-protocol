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
			public_key TEXT,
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
			time DATETIME,
			status TEXT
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
func (s *SQLiteStorage) CreateUser(username, domain, publicKey string) error {
	query := `INSERT INTO users (username, domain, public_key, created) VALUES (?, ?, ?, ?)`
	_, err := s.db.Exec(query, username, domain, publicKey, time.Now())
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
	query := `SELECT username, domain, public_key, created FROM users WHERE username = ? AND domain = ?`
	err := s.db.QueryRow(query, username, domain).Scan(&user.Username, &user.Domain, &user.PublicKey, &user.Created)
	if err == sql.ErrNoRows {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// StoreEmail stores an email
func (s *SQLiteStorage) StoreEmail(email Email) error {
	attachmentsJSON, _ := json.Marshal(email.Attachments)

	query := `INSERT INTO emails (id, sender, recipient, subject, body, attachments, time, status) 
			  VALUES (?, ?, ?, ?, ?, ?, ?, ?)`
	_, err := s.db.Exec(query, email.ID, email.From, email.To, email.Subject, email.Body, 
		string(attachmentsJSON), email.Time, email.Status)
	
	return err
}

// GetEmails retrieves emails for a user
func (s *SQLiteStorage) GetEmails(username, domain string) []Email {
	recipient := fmt.Sprintf("%s@%s", username, domain)
	query := `SELECT id, sender, recipient, subject, body, attachments, time, status 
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
			&attachmentsJSON, &email.Time, &email.Status)
		if err != nil {
			continue
		}
		
		json.Unmarshal([]byte(attachmentsJSON), &email.Attachments)
		emails = append(emails, email)
	}

	return emails
}

// Close closes the database connection
func (s *SQLiteStorage) Close() error {
	return s.db.Close()
}
