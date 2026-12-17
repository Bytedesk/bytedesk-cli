// Package auth implements login, status and logout.
//
// Secrets never enter argv: the token/password is read from stdin (piped or
// with echo disabled) or from $BYTEDESK_ACCESS_TOKEN. No plaintext file is
// ever written; the token goes to the OS keychain.
//
// License: AGPL-3.0
package auth

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/Bytedesk/bytedesk-cli/errs"
	"github.com/Bytedesk/bytedesk-cli/internal/client"
	"github.com/Bytedesk/bytedesk-cli/internal/cmdutil"
	"github.com/Bytedesk/bytedesk-cli/internal/core"
	"github.com/Bytedesk/bytedesk-cli/internal/credential"
	"github.com/Bytedesk/bytedesk-cli/internal/validate"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// NewCommand builds `bytedesk auth`.
func NewCommand() *cobra.Command {
	c := &cobra.Command{
		Use:   "auth",
		Short: "Manage login credentials",
	}
	c.AddCommand(newLoginCommand(), newStatusCommand(), newLogoutCommand())
	return c
}

func newLoginCommand() *cobra.Command {
	var (
		server           string
		username         string
		profileName      string
		accessTokenStdin bool
		passwordStdin    bool
		allowInsecure    bool
	)
	cmd := &cobra.Command{
		Use:   "login --server <url> (--access-token-stdin | --username <u> --password-stdin)",
		Short: "Log in to a bytedesk server",
		Long: `Log in to a bytedesk server.

Preferred: import an existing access token (copy it from a browser session):

  bytedesk auth login --server https://example.com --access-token-stdin < token.txt
  echo "$TOKEN" | bytedesk auth login --server https://example.com --access-token-stdin

Password login only works when the server has captcha disabled; the password is
read from stdin with echo disabled, never from a flag:

  bytedesk auth login --server https://example.com --username alice --password-stdin

The secret is stored in the OS keychain. It is never written to the config
file, never appears in argv, and is never printed.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runLogin(cmd.OutOrStdout(), cmd.Context(), cmd.InOrStdin(), server, username, profileName, accessTokenStdin, passwordStdin, allowInsecure)
		},
	}
	f := cmd.Flags()
	f.StringVar(&server, "server", "", "server base URL (https://...)")
	f.StringVar(&username, "username", "", "username for password login")
	f.StringVar(&profileName, "profile", "", "profile name to store the login under (default: derived from server)")
	f.BoolVar(&accessTokenStdin, "access-token-stdin", false, "read an existing access token from stdin")
	f.BoolVar(&passwordStdin, "password-stdin", false, "read the password from stdin (echo disabled when stdin is a TTY)")
	f.BoolVar(&allowInsecure, "allow-insecure-loopback", false, "allow http:// for loopback hosts (local development)")
	return cmd
}

func runLogin(stdout io.Writer, ctx context.Context, stdin io.Reader, server, username, profileName string, tokenStdin, passStdin, allowInsecure bool) error {
	base, err := validate.ServerURL(server, allowInsecure)
	if err != nil {
		return err
	}

	switch {
	case tokenStdin:
		token, err := readSecret(stdin, "Access token: ")
		if err != nil {
			return err
		}
		if token == "" {
			return errs.NewValidation(errs.SubtypeMissingArgument, "access-token-stdin", "access token is empty")
		}
		// Validate the token against the server: /auth/v1/login/accessToken
		// verifies an existing token and returns a fresh AuthResponse.
		c, err := client.New(client.Options{BaseURL: base, Token: token})
		if err != nil {
			return err
		}
		// The endpoint takes AuthRequest with the token in the body; it is not
		// an empty POST (the real server answers 400 i18n.invalid.request.body).
		resp, err := c.Do(ctx, client.Request{Method: http.MethodPost, Path: "/auth/v1/login/accessToken", Body: map[string]string{"accessToken": token}})
		if err != nil {
			return err
		}
		var ar authResponse
		if err := resp.Data(&ar); err != nil {
			return err
		}
		if ar.AccessToken == "" {
			return errs.NewAPI(errs.SubtypeDecodingFailed, "server accepted the token but returned no accessToken")
		}
		return persistLogin(stdout, base, profileName, ar.AccessToken, ar.Username(), allowInsecure)
	case passStdin:
		if username == "" {
			return errs.NewValidation(errs.SubtypeMissingArgument, "username", "--username is required with --password-stdin")
		}
		password, err := readSecret(stdin, "Password: ")
		if err != nil {
			return err
		}
		if password == "" {
			return errs.NewValidation(errs.SubtypeMissingArgument, "password-stdin", "password is empty")
		}
		// Password login has no token yet, so use an anonymous client.
		c, err := client.New(client.Options{BaseURL: base, Token: "anonymous"})
		if err != nil {
			return err
		}
		resp, err := c.Do(ctx, client.Request{Method: http.MethodPost, Path: "/auth/v1/login", Body: map[string]string{
			"username": username, "password": password,
		}})
		if err != nil {
			return err
		}
		var ar authResponse
		if err := resp.Data(&ar); err != nil {
			return err
		}
		if ar.AccessToken == "" {
			return errs.NewAPI(errs.SubtypeDecodingFailed, "login succeeded but no accessToken was returned")
		}
		return persistLogin(stdout, base, profileName, ar.AccessToken, username, allowInsecure)
	default:
		return errs.NewValidation(errs.SubtypeMissingArgument, "access-token-stdin", "pass --access-token-stdin (preferred) or --username <u> --password-stdin")
	}
}

// persistLogin stores the token in the keychain and the profile in config.
func persistLogin(w io.Writer, base *url.URL, profileName, token, username string, allowInsecure bool) error {
	name := profileName
	if name == "" {
		name = profileNameFor(base)
	}
	if err := credential.Store(name, token); err != nil {
		return err
	}
	cfg, err := core.Load()
	if err != nil {
		return errs.NewConfig(errs.SubtypeInvalidConfig, err.Error())
	}
	cfg.Profiles[name] = core.Profile{Name: name, Server: base.String(), Username: username}
	cfg.CurrentProfile = name
	if allowInsecure {
		cfg.AllowInsecureLoopback = true
	}
	if err := cfg.Save(); err != nil {
		// Do not leave a dangling keychain entry the config cannot reference.
		_ = credential.Delete(name)
		return errs.NewConfig(errs.SubtypeInvalidConfig, err.Error())
	}
	return cmdutil.Success(w, map[string]interface{}{
		"profile":  name,
		"server":   base.String(),
		"username": username,
		"loggedIn": true,
	}, nil)
}

// profileNameFor derives a default profile name from the server host.
func profileNameFor(u *url.URL) string {
	host := u.Hostname()
	if host == "" {
		return "default"
	}
	return host
}

// authResponse mirrors the backend AuthResponse: accessToken + user.
type authResponse struct {
	AccessToken string `json:"accessToken"`
	User        *struct {
		Username string `json:"username"`
		Nickname string `json:"nickname"`
		Uid      string `json:"uid"`
	} `json:"user"`
}

func (a authResponse) Username() string {
	if a.User != nil && a.User.Username != "" {
		return a.User.Username
	}
	return ""
}

// readSecret reads one line from r. When r is a TTY and prompt is non-empty
// the terminal echo is disabled so the secret is not shown.
func readSecret(r io.Reader, prompt string) (string, error) {
	if f, ok := r.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		fmt.Fprint(os.Stderr, prompt)
		b, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return "", errs.NewAuth(errs.SubtypeNoCredentials, "could not read secret from terminal: "+err.Error())
		}
		return strings.TrimSpace(string(b)), nil
	}
	line, err := bufio.NewReader(r).ReadString('\n')
	if err != nil && line == "" {
		if err == io.EOF {
			return "", nil
		}
		return "", errs.NewAuth(errs.SubtypeNoCredentials, "could not read secret from stdin: "+err.Error())
	}
	return strings.TrimSpace(line), nil
}
