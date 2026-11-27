package crypto

import (
	"testing"
	"time"
)

func TestReplyEncryption(t *testing.T) {
	key := [32]byte{1}
	const reply = "+620000000000"
	encrypted, err := EncryptReply(key, reply)
	if err != nil {
		t.Fatal(err)
	}
	plaintext, err := DecryptReply(key, encrypted)
	if err != nil || plaintext != reply {
		t.Fatalf("DecryptReply returned %q, %v", plaintext, err)
	}
	encrypted[len(encrypted)-1] ^= 1
	if _, err := DecryptReply(key, encrypted); err == nil {
		t.Fatal("DecryptReply accepted tampered ciphertext")
	}
	if _, err := DecryptReply(key, encrypted[:1]); err == nil {
		t.Fatal("DecryptReply accepted truncated ciphertext")
	}
}

func TestJWT(t *testing.T) {
	token, err := SignJWT("test-admin", "test-secret")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := VerifyJWT(token, "test-secret")
	if err != nil {
		t.Fatal(err)
	}
	if claims.Subject != "test-admin" || claims.ExpiresAt.Sub(claims.IssuedAt.Time) != 2*time.Hour {
		t.Fatalf("unexpected claims: %+v", claims)
	}
	if _, err := VerifyJWT(token, "wrong-secret"); err == nil {
		t.Fatal("VerifyJWT accepted the wrong signing secret")
	}
}
