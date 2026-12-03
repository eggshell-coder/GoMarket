package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	HTTPAddress            string
	DatabaseURL            string
	DatabaseMaxConnections int32
	ReadinessCheckTimeout  time.Duration
	ShutdownTimeout        time.Duration
	OrganizationID         int64
	AccessTokenSecret      []byte
	AppOrigin              string
	SecureCookies          bool
	TrustedProxyCIDRs      []*net.IPNet
}

func Load() (Config, error) {
	address := envOrDefault("HTTP_ADDR", ":"+envOrDefault("PORT", "8080"))
	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}

	maxConnections, err := envInt32("DB_MAX_CONNECTIONS", 10)
	if err != nil {
		return Config{}, err
	}
	if maxConnections < 1 || maxConnections > 100 {
		return Config{}, fmt.Errorf("DB_MAX_CONNECTIONS must be between 1 and 100")
	}
	organizationID, err := envInt64("AUTH_ORGANIZATION_ID", 1)
	if err != nil {
		return Config{}, err
	}
	if organizationID < 1 {
		return Config{}, fmt.Errorf("AUTH_ORGANIZATION_ID must be positive")
	}

	accessTokenSecret := os.Getenv("AUTH_ACCESS_TOKEN_SECRET")
	if len(accessTokenSecret) < 32 {
		return Config{}, fmt.Errorf("AUTH_ACCESS_TOKEN_SECRET must be at least 32 bytes")
	}

	appOrigin := strings.TrimSpace(os.Getenv("APP_ORIGIN"))
	if err := validateOrigin(appOrigin); err != nil {
		return Config{}, err
	}

	secureCookies, err := envBool("AUTH_COOKIE_SECURE", true)
	if err != nil {
		return Config{}, err
	}
	trustedProxyCIDRs, err := envCIDRs("TRUSTED_PROXY_CIDRS")
	if err != nil {
		return Config{}, err
	}

	return Config{
		HTTPAddress:            address,
		DatabaseURL:            databaseURL,
		DatabaseMaxConnections: maxConnections,
		ReadinessCheckTimeout:  2 * time.Second,
		ShutdownTimeout:        10 * time.Second,
		OrganizationID:         organizationID,
		AccessTokenSecret:      []byte(accessTokenSecret),
		AppOrigin:              appOrigin,
		SecureCookies:          secureCookies,
		TrustedProxyCIDRs:      trustedProxyCIDRs,
	}, nil
}

func envCIDRs(key string) ([]*net.IPNet, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return nil, nil
	}
	var networks []*net.IPNet
	for _, item := range strings.Split(value, ",") {
		cidr := strings.TrimSpace(item)
		_, network, err := net.ParseCIDR(cidr)
		if err != nil {
			return nil, fmt.Errorf("%s contains invalid CIDR %q: %w", key, cidr, err)
		}
		networks = append(networks, network)
	}
	return networks, nil
}

func envOrDefault(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func envInt32(key string, fallback int32) (int32, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback, nil
	}

	parsed, err := strconv.ParseInt(value, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer: %w", key, err)
	}
	return int32(parsed), nil
}

func envInt64(key string, fallback int64) (int64, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer: %w", key, err)
	}
	return parsed, nil
}

func envBool(key string, fallback bool) (bool, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("%s must be true or false: %w", key, err)
	}
	return parsed, nil
}

func validateOrigin(value string) error {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" ||
		(parsed.Scheme != "http" && parsed.Scheme != "https") ||
		parsed.Path != "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return fmt.Errorf("APP_ORIGIN must be an http(s) origin without a path, query, or fragment")
	}
	return nil
}
