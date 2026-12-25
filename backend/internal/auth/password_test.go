package auth

import (
	"strings"
	"testing"
)

func TestPrehashMatchesSpringSha256BcryptInput(t *testing.T) {
	got := prehashPassword("Strong1!", "test-pepper")
	const want = "b2cIxxyjtstrDuQKBnnvXxkrSipWgsJ0ZPrWYBawXgM"
	if got != want {
		t.Fatalf("prehashPassword() = %q, want %q", got, want)
	}
}

func TestPasswordHashRoundTripUsesQuackTrackPrefix(t *testing.T) {
	hash, err := HashPassword("Strong1!", "test-pepper")
	if err != nil {
		t.Fatalf("HashPassword() error = %v", err)
	}
	if !strings.HasPrefix(hash, currentPasswordPrefix) {
		t.Fatalf("HashPassword() = %q, want prefix %q", hash, currentPasswordPrefix)
	}
	if !CheckPassword("Strong1!", hash, "test-pepper") {
		t.Fatal("CheckPassword() rejected the password that created the hash")
	}
	if CheckPassword("wrong-password", hash, "test-pepper") {
		t.Fatal("CheckPassword() accepted the wrong password")
	}
}
