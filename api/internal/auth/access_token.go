package auth

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	accessTokenIssuer   = "gomarket-api"
	accessTokenAudience = "gomarket-web"
	accessTokenTTL      = 15 * time.Minute
	refreshTokenTTL     = 30 * 24 * time.Hour
)

type accessClaims struct {
	OrganizationID int64  `json:"org_id"`
	FamilyKey      string `json:"session_family"`
	jwt.RegisteredClaims
}

func signAccessToken(secret []byte, userID, organizationID int64, familyKey string, now time.Time) (string, time.Time, error) {
	expiresAt := now.Add(accessTokenTTL)
	var tokenID [16]byte
	if _, err := rand.Read(tokenID[:]); err != nil {
		return "", time.Time{}, fmt.Errorf("generate access token ID: %w", err)
	}

	claims := accessClaims{
		OrganizationID: organizationID,
		FamilyKey:      familyKey,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    accessTokenIssuer,
			Subject:   strconv.FormatInt(userID, 10),
			Audience:  jwt.ClaimStrings{accessTokenAudience},
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(now),
			ID:        hex.EncodeToString(tokenID[:]),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(secret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("sign access token: %w", err)
	}
	return signed, expiresAt, nil
}

func parseAccessToken(secret []byte, raw string, now time.Time) (Principal, error) {
	claims := &accessClaims{}
	token, err := jwt.ParseWithClaims(raw, claims, func(token *jwt.Token) (any, error) {
		if token.Method != jwt.SigningMethodHS256 {
			return nil, ErrInvalidAccessToken
		}
		return secret, nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(accessTokenIssuer),
		jwt.WithAudience(accessTokenAudience),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
		jwt.WithLeeway(5*time.Second),
		jwt.WithTimeFunc(func() time.Time { return now }),
	)
	if err != nil || token == nil || !token.Valid || claims.FamilyKey == "" || claims.OrganizationID < 1 {
		return Principal{}, ErrInvalidAccessToken
	}
	userID, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil || userID < 1 {
		return Principal{}, ErrInvalidAccessToken
	}
	return Principal{
		UserID:         userID,
		OrganizationID: claims.OrganizationID,
		FamilyKey:      claims.FamilyKey,
	}, nil
}
