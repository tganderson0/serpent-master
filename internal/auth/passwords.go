package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	memory      = 64 * 1024
	iterations  = 3
	parallelism = 4
	saltSize    = 16
	hashSize    = 32
)

var errInvalidHash = errors.New("invalid password hash")

func hashPassword(password string) (string, error) {
	salt := make([]byte, saltSize)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, iterations, memory, parallelism, hashSize)
	encoding := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, memory, iterations, parallelism,
		encoding.EncodeToString(salt), encoding.EncodeToString(key)), nil
}

func verifyPassword(password, encoded string) (matches, needsRehash bool, err error) {
	fields := strings.Split(encoded, "$")
	if len(fields) != 6 || fields[0] != "" || fields[1] != "argon2id" || fields[2] != "v=19" {
		return false, false, errInvalidHash
	}
	var m, t uint32
	var p uint8
	_, err = fmt.Sscanf(fields[3], "m=%d,t=%d,p=%d", &m, &t, &p)
	if err != nil || m < 8*uint32(p) || m > 128*1024 || t == 0 || t > 6 || p == 0 || p > 8 {
		return false, false, errInvalidHash
	}
	if fields[3] != fmt.Sprintf("m=%d,t=%d,p=%d", m, t, p) {
		return false, false, errInvalidHash
	}

	encoding := base64.RawStdEncoding.Strict()
	salt, saltErr := encoding.DecodeString(fields[4])
	expected, hashErr := encoding.DecodeString(fields[5])
	if saltErr != nil || hashErr != nil || len(salt) != saltSize || len(expected) != hashSize {
		return false, false, errInvalidHash
	}
	actual := argon2.IDKey([]byte(password), salt, t, m, p, hashSize)
	return subtle.ConstantTimeCompare(actual, expected) == 1, m != memory || t != iterations || p != parallelism, nil
}
