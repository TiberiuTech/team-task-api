package auth

import (
	"strings"
	"testing"
	"time"
)

func TestTokenRoundTripAndExpiry(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	key := []byte("a-test-secret-long-enough-to-sign-tokens")
	token, err := Issue("user-id", key, now)
	if err != nil {
		t.Fatal(err)
	}

	claims, err := Parse(token, key, now.Add(time.Minute))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if claims.Subject != "user-id" {
		t.Fatalf("subject = %q, want user-id", claims.Subject)
	}
	if _, err := Parse(token, key, now.Add(TokenLifetime)); err != ErrInvalidToken {
		t.Fatalf("expired token error = %v, want ErrInvalidToken", err)
	}
}

func TestTokenRejectsTamperingAndWrongKey(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	token, err := Issue("user-id", []byte("first-test-secret-long-enough"), now)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(token, ".")
	parts[1] = strings.TrimSuffix(parts[1], "A") + "A"
	if _, err := Parse(strings.Join(parts, "."), []byte("first-test-secret-long-enough"), now); err == nil {
		t.Fatal("tampered token was accepted")
	}
	if _, err := Parse(token, []byte("different-test-secret-long-enough"), now); err == nil {
		t.Fatal("token signed by another key was accepted")
	}
}
