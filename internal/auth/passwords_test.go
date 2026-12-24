package auth

import (
	"strings"
	"testing"
)

func TestPasswordHash(t *testing.T) {
	password := strings.Repeat("é", 64)
	first, err := hashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	second, err := hashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	if first == second || !strings.HasPrefix(first, "$argon2id$v=19$") {
		t.Fatal("expected independently salted Argon2id PHC hashes")
	}
	if ok, rehash, err := verifyPassword(password, first); err != nil || !ok || rehash {
		t.Fatalf("correct password: matched=%t rehash=%t err=%v", ok, rehash, err)
	}
	if ok, _, err := verifyPassword(password+"x", first); err != nil || ok {
		t.Fatalf("wrong password: matched=%t err=%v", ok, err)
	}
	if _, _, err := verifyPassword(password, strings.Replace(first, "m=65536", "m=99999999", 1)); err == nil {
		t.Fatal("expected excessive memory cost to be rejected")
	}
}
