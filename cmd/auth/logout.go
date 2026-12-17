// auth logout: revoke server-side, then clear the local secret.
//
// A failed server revocation is reported, never masked as success; the local
// secret is still cleared so the user is not stuck logged in.
//
// License: AGPL-3.0
package auth

import (
	"net/http"

	"github.com/Bytedesk/bytedesk-cli/errs"
	"github.com/Bytedesk/bytedesk-cli/internal/client"
	"github.com/Bytedesk/bytedesk-cli/internal/cmdutil"
	"github.com/Bytedesk/bytedesk-cli/internal/credential"
	"github.com/spf13/cobra"
)

func newLogoutCommand() *cobra.Command {
	var localOnly bool
	cmd := &cobra.Command{
		Use:   "logout",
		Short: "Revoke the token server-side and clear local credentials",
		Long: `Log out of the active profile.

The token is revoked on the server via POST /api/v1/user/logout and then
removed from the OS keychain. If the server call fails the local secret is
still cleared and the output reports serverRevoked=false with the error, so a
failure is never presented as a full success. Use --local to skip the server
call entirely.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			f, err := cmdutil.New()
			if err != nil {
				return err
			}
			profile, err := f.Profile()
			if err != nil {
				return err
			}
			out := map[string]interface{}{"profile": profile.Name, "serverRevoked": false, "localCleared": false}
			if !localOnly {
				if c, cerr := f.Client(); cerr == nil {
					if _, derr := c.Do(cmd.Context(), client.Request{Method: http.MethodPost, Path: "/api/v1/user/logout"}); derr == nil {
						out["serverRevoked"] = true
					} else {
						out["serverError"] = derr.Error()
					}
				} else {
					out["serverError"] = cerr.Error()
				}
			} else {
				out["serverRevoked"] = nil
				out["localOnly"] = true
			}
			if err := credential.Delete(profile.Name); err != nil {
				return errs.NewInternal("clear keychain entry: " + err.Error())
			}
			out["localCleared"] = true
			return cmdutil.Success(cmd.OutOrStdout(), out, nil)
		},
	}
	cmd.Flags().BoolVar(&localOnly, "local", false, "only clear the local secret, skip server revocation")
	return cmd
}
