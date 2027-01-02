package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
)

type Config struct {
	Port                string
	DatabaseURL         string
	JellyfinServers     string
	LogLevel            slog.Level
	RegistrationEnabled bool
	SecureCookies       bool
}

func Load() (Config, error) {
	cfg := Config{Port: os.Getenv("APP_PORT"), DatabaseURL: os.Getenv("DATABASE_URL"), JellyfinServers: os.Getenv("JELLYFIN_SERVERS")}
	if cfg.Port == "" {
		cfg.Port = "8080"
	}
	port, err := strconv.Atoi(cfg.Port)
	if err != nil || port < 1 || port > 65535 {
		return cfg, fmt.Errorf("APP_PORT must be between 1 and 65535")
	}
	if cfg.DatabaseURL == "" {
		return cfg, fmt.Errorf("DATABASE_URL is required")
	}
	if level := os.Getenv("LOG_LEVEL"); level != "" {
		if err := cfg.LogLevel.UnmarshalText([]byte(level)); err != nil {
			return cfg, fmt.Errorf("invalid LOG_LEVEL: %w", err)
		}
	}
	switch os.Getenv("APP_ENV") {
	case "", "production":
		cfg.SecureCookies = true
	case "development":
	default:
		return cfg, fmt.Errorf("APP_ENV must be production or development")
	}
	if registration := os.Getenv("REGISTRATION_ENABLED"); registration != "" {
		cfg.RegistrationEnabled, err = strconv.ParseBool(registration)
		if err != nil {
			return cfg, fmt.Errorf("REGISTRATION_ENABLED must be a boolean")
		}
	}
	return cfg, nil
}
