// Package credential stores and retrieves access tokens.
//
// Resolution order when reading:
//  1. $BYTEDESK_ACCESS_TOKEN (explicit, auditable env injection for CI)
//  2. OS keychain entry for the active profile
//
// There is deliberately no plaintext-file fallback: if the keychain is
// unavailable and no token was injected, login fails loudly.
//
// License: AGPL-3.0
package credential

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/zalando/go-keyring"
)

// TokenEnv is the explicit non-interactive token source.
const TokenEnv = "BYTEDESK_ACCESS_TOKEN"

// service is the keychain service name.
const service = "bytedesk-cli"

// Store writes the token for profile into the keychain. Empty tokens delete it.
func Store(profile, token string) error {
	key := service + ":" + profile
	if token == "" {
		if err := keyring.Delete(service, key); err != nil && !errors.Is(err, keyring.ErrNotFound) {
			return fmt.Errorf("delete keychain entry: %w", err)
		}
		return nil
	}
	if err := keyring.Set(service, key, token); err != nil {
		return fmt.Errorf("store keychain entry (keychain unavailable? set %s for explicit injection): %w", TokenEnv, err)
	}
	return nil
}

// Load returns the token for profile.
func Load(profile string) (string, error) {
	if t := strings.TrimSpace(os.Getenv(TokenEnv)); t != "" {
		return t, nil
	}
	t, err := keyring.Get(service, service+":"+profile)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read keychain entry: %w", err)
	}
	return t, nil
}

// Delete removes the token for profile.
func Delete(profile string) error { return Store(profile, "") }

// Redact returns a masked form safe for logs and dry-run previews.
func Redact(token string) string {
	if token == "" {
		return ""
	}
	if len(token) <= 8 {
		return "****"
	}
	return token[:4] + "…" + token[len(token)-4:]
}
