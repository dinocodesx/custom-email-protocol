package pow

import (
	"crypto/sha256"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ProofOfWork handles proof-of-work verification and generation
type ProofOfWork struct {
	Difficulty int
	Expiry     time.Duration
}

// New creates a new ProofOfWork instance
func New(difficulty int) *ProofOfWork {
	return &ProofOfWork{
		Difficulty: difficulty,
		Expiry:     time.Hour,
	}
}

// Verify checks if the proof-of-work is valid
func (pow *ProofOfWork) Verify(proofWork, resource string) bool {
	if proofWork == "" {
		return false
	}

	// Format: nonce:timestamp:resource
	parts := strings.Split(proofWork, ":")
	if len(parts) != 3 {
		return false
	}

	// Check if resource matches
	if parts[2] != resource {
		return false
	}

	// Check timestamp
	timestamp, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return false
	}

	if time.Since(time.Unix(timestamp, 0)) > pow.Expiry {
		return false
	}

	// Verify proof of work using SHA-256 (upgraded from SHA-1)
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(proofWork)))

	// Count leading zeros
	leadingZeros := 0
	for _, char := range hash {
		if char == '0' {
			leadingZeros++
		} else {
			break
		}
	}

	return leadingZeros >= pow.Difficulty
}

// Generate creates a proof-of-work for the given resource
func (pow *ProofOfWork) Generate(resource string) string {
	timestamp := time.Now().Unix()
	var nonce uint64 = 0

	for {
		proofWork := fmt.Sprintf("%d:%d:%s", nonce, timestamp, resource)
		hash := fmt.Sprintf("%x", sha256.Sum256([]byte(proofWork)))

		leadingZeros := 0
		for _, char := range hash {
			if char == '0' {
				leadingZeros++
			} else {
				break
			}
		}

		if leadingZeros >= pow.Difficulty {
			return proofWork
		}

		nonce++

		// Prevent infinite loops (safety break)
		if nonce > 10000000 {
			break
		}
	}

	return ""
}
