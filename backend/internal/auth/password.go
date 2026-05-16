package auth

import (
	"crypto/sha256"
	"encoding/base64"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

const currentPasswordPrefix = "{qt-sha256-bcrypt}"

func HashPassword(password string, pepper string) (string, error) {
	hashed, err := bcrypt.GenerateFromPassword([]byte(prehashPassword(password, pepper)), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return currentPasswordPrefix + string(hashed), nil
}

func CheckPassword(password string, storedHash string, pepper string) bool {
	if password == "" || strings.TrimSpace(storedHash) == "" {
		return false
	}
	if strings.HasPrefix(storedHash, currentPasswordPrefix) {
		return bcrypt.CompareHashAndPassword(
			[]byte(strings.TrimPrefix(storedHash, currentPasswordPrefix)),
			[]byte(prehashPassword(password, pepper)),
		) == nil
	}
	return bcrypt.CompareHashAndPassword([]byte(storedHash), []byte(password+pepper)) == nil
}

func HasCurrentPrefix(storedHash string) bool {
	return strings.HasPrefix(storedHash, currentPasswordPrefix)
}

func prehashPassword(password string, pepper string) string {
	digest := sha256.New()
	digest.Write([]byte(pepper))
	digest.Write([]byte{0})
	digest.Write([]byte(password))
	return base64.RawURLEncoding.EncodeToString(digest.Sum(nil))
}
