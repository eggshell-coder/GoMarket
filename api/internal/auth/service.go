package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/mail"
	"runtime"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrInvalidCredentials     = errors.New("invalid email or password")
	ErrInvalidAccessToken     = errors.New("invalid access token")
	ErrInvalidRefreshToken    = errors.New("invalid refresh token")
	ErrEmailAlreadyRegistered = errors.New("email is already registered")
	ErrPasswordPolicy         = errors.New("password must contain 12 to 128 bytes")
	ErrInvalidEmail           = errors.New("email address is invalid")
	ErrInsufficientPermission = errors.New("permission denied")
)

type Principal struct {
	UserID         int64
	OrganizationID int64
	FamilyKey      string
}

type Profile struct {
	ID             int64     `json:"id"`
	OrganizationID int64     `json:"organization_id"`
	Email          string    `json:"email"`
	Status         string    `json:"status"`
	Roles          []string  `json:"roles"`
	CreatedAt      time.Time `json:"created_at"`
}

type Session struct {
	AccessToken  string
	AccessExpiry time.Time
	RefreshToken string
	CSRFToken    string
}

type Service struct {
	repository        *repository
	organizationID    int64
	accessTokenKey    []byte
	dummyPasswordHash string
	passwordSlots     chan struct{}
}

func NewService(pool *pgxpool.Pool, organizationID int64, accessTokenKey []byte) (*Service, error) {
	if pool == nil {
		return nil, fmt.Errorf("database pool is required")
	}
	if organizationID < 1 {
		return nil, fmt.Errorf("organization ID must be positive")
	}
	if len(accessTokenKey) < 32 {
		return nil, fmt.Errorf("access token signing key must be at least 32 bytes")
	}
	// Bound simultaneous Argon2 work so a burst of login/register traffic cannot
	// multiply the configured memory cost without limit.
	passwordWorkers := runtime.NumCPU()
	if passwordWorkers > 4 {
		passwordWorkers = 4
	}
	if passwordWorkers < 1 {
		passwordWorkers = 1
	}
	dummyHash, err := HashPassword("not-a-real-password-used-for-timing-only")
	if err != nil {
		return nil, fmt.Errorf("initialize login timing hash: %w", err)
	}
	return &Service{
		repository:        newRepository(pool),
		organizationID:    organizationID,
		accessTokenKey:    append([]byte(nil), accessTokenKey...),
		dummyPasswordHash: dummyHash,
		passwordSlots:     make(chan struct{}, passwordWorkers),
	}, nil
}

func (service *Service) Register(ctx context.Context, email, password string) error {
	canonicalEmail, err := normalizeEmail(email)
	if err != nil {
		return err
	}
	passwordHash, err := service.hashPassword(ctx, password)
	if err != nil {
		return err
	}
	_, err = service.repository.createUser(ctx, service.organizationID, canonicalEmail, passwordHash)
	return err
}

func (service *Service) Login(ctx context.Context, email, password string) (Session, error) {
	canonicalEmail, err := normalizeEmail(email)
	if err != nil {
		// Keep the work-factor close to the unknown-account path.
		_, _ = service.verifyPassword(ctx, service.dummyPasswordHash, password)
		return Session{}, ErrInvalidCredentials
	}

	userID, passwordHash, active, err := service.repository.findCredential(ctx, service.organizationID, canonicalEmail)
	if errors.Is(err, ErrInvalidCredentials) {
		_, _ = service.verifyPassword(ctx, service.dummyPasswordHash, password)
		return Session{}, ErrInvalidCredentials
	}
	if err != nil {
		return Session{}, err
	}
	passwordMatches, err := service.verifyPassword(ctx, passwordHash, password)
	if err != nil {
		return Session{}, err
	}
	if !passwordMatches || !active {
		return Session{}, ErrInvalidCredentials
	}
	return service.createSession(ctx, userID, service.organizationID, "")
}

func (service *Service) hashPassword(ctx context.Context, password string) (string, error) {
	select {
	case service.passwordSlots <- struct{}{}:
		defer func() { <-service.passwordSlots }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	return HashPassword(password)
}

func (service *Service) verifyPassword(ctx context.Context, encodedHash, password string) (bool, error) {
	select {
	case service.passwordSlots <- struct{}{}:
		defer func() { <-service.passwordSlots }()
	case <-ctx.Done():
		return false, ctx.Err()
	}
	return VerifyPassword(encodedHash, password), nil
}

func (service *Service) Refresh(ctx context.Context, refreshToken string) (Session, error) {
	if refreshToken == "" || len(refreshToken) > 256 {
		return Session{}, ErrInvalidRefreshToken
	}
	newRefreshToken, err := randomToken(32)
	if err != nil {
		return Session{}, err
	}
	csrfToken, err := randomToken(32)
	if err != nil {
		return Session{}, err
	}
	organizationID, userID, familyKey, err := service.repository.rotateSession(
		ctx,
		hashToken(refreshToken),
		hashToken(newRefreshToken),
		time.Now().Add(refreshTokenTTL),
	)
	if err != nil {
		return Session{}, err
	}
	accessToken, accessExpiry, err := signAccessToken(service.accessTokenKey, userID, organizationID, familyKey, time.Now())
	if err != nil {
		_ = service.repository.revokeRefreshFamily(ctx, hashToken(newRefreshToken))
		return Session{}, err
	}
	return Session{
		AccessToken:  accessToken,
		AccessExpiry: accessExpiry,
		RefreshToken: newRefreshToken,
		CSRFToken:    csrfToken,
	}, nil
}

func (service *Service) Logout(ctx context.Context, refreshToken string) error {
	if refreshToken == "" || len(refreshToken) > 256 {
		return nil
	}
	return service.repository.revokeRefreshFamily(ctx, hashToken(refreshToken))
}

func (service *Service) AuthenticateAccess(ctx context.Context, rawToken string) (Principal, error) {
	principal, err := parseAccessToken(service.accessTokenKey, rawToken, time.Now())
	if err != nil {
		return Principal{}, err
	}
	active, err := service.repository.sessionFamilyActive(ctx, principal.OrganizationID, principal.UserID, principal.FamilyKey)
	if err != nil {
		return Principal{}, err
	}
	if !active {
		return Principal{}, ErrInvalidAccessToken
	}
	return principal, nil
}

func (service *Service) HasPermission(ctx context.Context, principal Principal, permissionKey string) (bool, error) {
	return service.repository.hasPermission(ctx, principal.OrganizationID, principal.UserID, permissionKey)
}

func (service *Service) Profile(ctx context.Context, principal Principal) (Profile, error) {
	return service.repository.profile(ctx, principal.OrganizationID, principal.UserID)
}

func (service *Service) createSession(ctx context.Context, userID, organizationID int64, familyKey string) (Session, error) {
	refreshToken, err := randomToken(32)
	if err != nil {
		return Session{}, err
	}
	csrfToken, err := randomToken(32)
	if err != nil {
		return Session{}, err
	}
	if familyKey == "" {
		familyKey, err = randomToken(32)
		if err != nil {
			return Session{}, err
		}
	}
	accessToken, accessExpiry, err := signAccessToken(service.accessTokenKey, userID, organizationID, familyKey, time.Now())
	if err != nil {
		return Session{}, err
	}
	if err := service.repository.createSession(ctx, organizationID, userID, familyKey, hashToken(refreshToken), time.Now().Add(refreshTokenTTL)); err != nil {
		return Session{}, err
	}
	return Session{
		AccessToken:  accessToken,
		AccessExpiry: accessExpiry,
		RefreshToken: refreshToken,
		CSRFToken:    csrfToken,
	}, nil
}

func normalizeEmail(email string) (string, error) {
	canonical := strings.ToLower(strings.TrimSpace(email))
	if len(canonical) == 0 || len(canonical) > 320 {
		return "", ErrInvalidEmail
	}
	parsed, err := mail.ParseAddress(canonical)
	if err != nil || parsed.Address != canonical {
		return "", ErrInvalidEmail
	}
	return canonical, nil
}

func randomToken(size int) (string, error) {
	value := make([]byte, size)
	if _, err := rand.Read(value); err != nil {
		return "", fmt.Errorf("generate session token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(value), nil
}

func hashToken(raw string) []byte {
	hash := sha256.Sum256([]byte(raw))
	return hash[:]
}
