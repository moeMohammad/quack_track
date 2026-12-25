package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

// NewToken returns an opaque secret. Store only its HashToken.
func NewToken() string {
	var random [32]byte
	rand.Read(random[:])
	return base64.RawURLEncoding.EncodeToString(random[:])
}

func HashToken(token string) string {
	hashed := sha256.Sum256([]byte(token))
	return base64.RawURLEncoding.EncodeToString(hashed[:])
}
