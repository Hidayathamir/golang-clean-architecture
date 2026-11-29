package config_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
)

func TestConfig_ValidateAuthJWTSecret(t *testing.T) {
	validSecret := "0123456789abcdef0123456789abcdef"

	testCases := []struct {
		name    string
		secret  string
		wantErr bool
	}{
		{name: "rejects the published template placeholder", secret: "change-me", wantErr: true},
		{name: "rejects the placeholder in another case", secret: "Change-Me", wantErr: true},
		{name: "rejects an empty secret", secret: "", wantErr: true},
		{name: "rejects a secret shorter than the HMAC minimum", secret: "test-secret", wantErr: true},
		{name: "rejects a secret one byte short of the minimum", secret: validSecret[:31], wantErr: true},
		{name: "accepts a secret at the minimum length", secret: validSecret[:32], wantErr: false},
		{name: "accepts a long random secret", secret: validSecret, wantErr: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.NewConfig()
			cfg.SetAuthJWTSecret(tc.secret)

			err := cfg.ValidateAuthJWTSecret()

			if tc.wantErr {
				require.Error(t, err)
				assert.Contains(t, err.Error(), config.AuthJWTSecret)
				return
			}

			require.NoError(t, err)
		})
	}
}

func TestConfig_GetAuthEnforceEmailVerification_DefaultsToFalse(t *testing.T) {
	cfg := config.NewConfig()

	assert.False(t, cfg.GetAuthEnforceEmailVerification())
}
