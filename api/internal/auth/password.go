package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	argonMemoryKiB  uint32 = 19 * 1024
	argonIterations uint32 = 2
	argonParallel   uint8  = 1
	argonSaltBytes         = 16
	argonKeyBytes          = 32
)

func HashPassword(password string) (string, error) {
	if len(password) < 12 || len(password) > 128 {
		return "", ErrPasswordPolicy
	}

	salt := make([]byte, argonSaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate password salt: %w", err)
	}
	derived := argon2.IDKey([]byte(password), salt, argonIterations, argonMemoryKiB, argonParallel, argonKeyBytes)
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s",
		argonMemoryKiB,
		argonIterations,
		argonParallel,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(derived),
	), nil
}

func VerifyPassword(encodedHash, password string) bool {
	if len(encodedHash) > 512 || len(password) > 128 {
		return false
	}
	parts := strings.Split(encodedHash, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != "v=19" {
		return false
	}

	var memory, iterations uint32
	var parallel uint8
	for _, item := range strings.Split(parts[3], ",") {
		keyValue := strings.SplitN(item, "=", 2)
		if len(keyValue) != 2 {
			return false
		}
		switch keyValue[0] {
		case "m":
			parsed, err := strconv.ParseUint(keyValue[1], 10, 32)
			if err != nil {
				return false
			}
			memory = uint32(parsed)
		case "t":
			parsed, err := strconv.ParseUint(keyValue[1], 10, 32)
			if err != nil {
				return false
			}
			iterations = uint32(parsed)
		case "p":
			parsed, err := strconv.ParseUint(keyValue[1], 10, 8)
			if err != nil {
				return false
			}
			parallel = uint8(parsed)
		default:
			return false
		}
	}
	// Bound parameters read from the database so a corrupted or malicious hash
	// cannot force unbounded CPU or memory use during login.
	if memory < 8*1024 || memory > 128*1024 || iterations < 1 || iterations > 5 || parallel < 1 || parallel > 4 {
		return false
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) < 8 || len(salt) > 64 {
		return false
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(expected) < 16 || len(expected) > 64 {
		return false
	}
	actual := argon2.IDKey([]byte(password), salt, iterations, memory, parallel, uint32(len(expected)))
	return subtle.ConstantTimeCompare(actual, expected) == 1
}
