// auth status: local credential state; --check verifies against the server.
//
// Never prints the token.
//
// License: AGPL-3.0
package auth

import (
	"io"
	"net/http"

	"github.com/Bytedesk/bytedesk-cli/internal/client"
	"github.com/Bytedesk/bytedesk-cli/internal/cmdutil"
	"github.com/spf13/cobra"
)

func newStatusCommand() *cobra.Command {
	var check bool
	cmd := &cobra.Command{
		Use:   "status [--check]",
		Short: "Show login status without printing the token",
		Long: `Show whether a token is available for the active profile.

By default this only inspects local state and makes no network request. With
--check the token is verified by calling GET /api/v1/user/profile; the
response's username, nickname, uid and current organization are shown. The
token itself is never printed.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			f, err := cmdutil.New()
			if err != nil {
				return err
			}
			out := map[string]interface{}{"authenticated": false}
			profile, perr := f.Profile()
			if perr == nil {
				out["profile"] = profile.Name
				out["server"] = profile.Server
			}
			token, terr := f.Token()
			if perr == nil && terr == nil && token != "" {
				out["authenticated"] = true
			}
			if check {
				if !out["authenticated"].(bool) {
					return authStatus(cmd.OutOrStdout(), out)
				}
				c, err := f.Client()
				if err != nil {
					return err
				}
				resp, err := c.Do(cmd.Context(), client.Request{Method: http.MethodGet, Path: "/api/v1/user/profile"})
				if err != nil {
					return err
				}
				var u userProfile
				if err := resp.Data(&u); err != nil {
					return err
				}
				out["username"] = u.Username
				out["nickname"] = u.Nickname
				out["uid"] = u.Uid
				if u.CurrentOrganization != nil {
					out["currentOrganization"] = map[string]string{"uid": u.CurrentOrganization.UID, "name": u.CurrentOrganization.Name}
				} else {
					out["currentOrganization"] = nil
				}
				if roles := u.CurrentRoles; len(roles) > 0 {
					names := make([]string, 0, len(roles))
					for _, r := range roles {
						names = append(names, r.Name)
					}
					out["currentRoles"] = names
				}
			}
			return authStatus(cmd.OutOrStdout(), out)
		},
	}
	cmd.Flags().BoolVar(&check, "check", false, "verify the token against the server (GET /api/v1/user/profile)")
	return cmd
}

func authStatus(w io.Writer, out map[string]interface{}) error {
	return cmdutil.Success(w, out, nil)
}

// userProfile mirrors the fields of /api/v1/user/profile the CLI relies on.
// currentOrganization is an object on the server (OrganizationResponseSimple),
// not a uid string; currentRoles is a set of role objects.
type userProfile struct {
	Username            string `json:"username"`
	Nickname            string `json:"nickname"`
	Uid                 string `json:"uid"`
	CurrentOrganization *struct {
		UID  string `json:"uid"`
		Name string `json:"name"`
	} `json:"currentOrganization"`
	CurrentRoles []struct {
		UID  string `json:"uid"`
		Name string `json:"name"`
	} `json:"currentRoles"`
}
