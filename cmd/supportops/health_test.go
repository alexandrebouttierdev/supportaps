package main

import (
	"strings"
	"testing"
)

func TestHealthcheckRejectsMalformedPort(t *testing.T) {
	for _, port := range []string{"0", "-1", "65536", "1/ready", "x"} {
		t.Run(port, func(t *testing.T) {
			t.Setenv("APP_PORT", port)
			err := healthcheck(t.Context())
			if err == nil || !strings.Contains(err.Error(), "APP_PORT invalide") {
				t.Fatalf("le port %q n’a pas été rejeté : %v", port, err)
			}
		})
	}
}
