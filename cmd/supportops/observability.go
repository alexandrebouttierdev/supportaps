package main

import (
	"errors"
	"log/slog"
	"os"
	"strings"

	"github.com/alexandrebouttierdev/supportaps/internal/security"
)

func configureLogs() error {
	var level slog.Level
	if raw := os.Getenv("LOG_LEVEL"); raw != "" {
		if err := level.UnmarshalText([]byte(raw)); err != nil {
			return errors.New("LOG_LEVEL invalide")
		}
	}
	options := &slog.HandlerOptions{Level: level}
	var handler slog.Handler
	switch os.Getenv("LOG_FORMAT") {
	case "", "json":
		handler = slog.NewJSONHandler(os.Stdout, options)
	case "text":
		handler = slog.NewTextHandler(os.Stdout, options)
	default:
		return errors.New("LOG_FORMAT invalide")
	}
	slog.SetDefault(slog.New(handler))
	return nil
}

func configuredMetrics() (string, error) {
	switch os.Getenv("METRICS_ENABLED") {
	case "", "false":
		return "", nil
	case "true":
		body, err := security.ReadSecret(os.Getenv("METRICS_TOKEN_FILE"), 1024)
		if err != nil {
			return "", errors.New("METRICS_TOKEN_FILE requis et illisible")
		}
		token := strings.TrimSpace(string(body))
		if len(token) < 32 || len(token) > 256 || strings.ContainsAny(token, " \r\n\t") {
			return "", errors.New("jeton des métriques invalide")
		}
		return security.Digest(token), nil
	default:
		return "", errors.New("METRICS_ENABLED invalide")
	}
}
