package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Verified Wonder King Argon2i parameters (docs/20-headless-canais.md §1):
// Argon2i v19, t=2, m=16384 KiB (16 MiB), p=2 lanes, len=16 bytes (32 hex chars).
const (
	ArgonTime       uint32 = 2
	ArgonMemory     uint32 = 16384
	ArgonThreads    uint8  = 2
	ArgonKeyLen     uint32 = 16
	ArgonHexHashLen int    = int(ArgonKeyLen) * 2
)

// HashPassword computes the Argon2i hex digest for a plaintext password and UTF-8 salt.
func HashPassword(password, salt string) string {
	sum := argon2.Key([]byte(password), []byte(salt), ArgonTime, ArgonMemory, ArgonThreads, ArgonKeyLen)
	return hex.EncodeToString(sum)
}

// VerifyPassword compares a plaintext password + salt against a stored hex digest in constant time.
// Explicitly rejects empty hashes, wrong-length hashes (!= 32 hex chars / 16 bytes), and invalid hex
// to eliminate legacy wk3r-pi empty-hash authentication bypasses (docs/22 §4.2).
func VerifyPassword(password, salt, expectedHex string) bool {
	trimmed := strings.TrimSpace(expectedHex)
	if len(trimmed) != ArgonHexHashLen {
		return false
	}
	expectedBytes, err := hex.DecodeString(trimmed)
	if err != nil || len(expectedBytes) != int(ArgonKeyLen) {
		return false
	}
	actualBytes := argon2.Key([]byte(password), []byte(salt), ArgonTime, ArgonMemory, ArgonThreads, ArgonKeyLen)
	return subtle.ConstantTimeCompare(actualBytes, expectedBytes) == 1
}

// GenerateSalt creates a cryptographically random 16-byte hex-encoded salt string.
func GenerateSalt() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}
	return hex.EncodeToString(buf), nil
}
