# auth

## auth login

**WHEN**: first use, or the token has expired.
**AVOID**: putting a secret in argv — there is no `--password` or `--token`
flag on purpose.

```bash
# Preferred: import an existing access token (validated against the server).
echo "$TOKEN" | bytedesk auth login --server https://host --access-token-stdin
bytedesk auth login --server https://host --access-token-stdin < token.txt

# Password login — only when the server has captcha disabled.
bytedesk auth login --server https://host --username alice --password-stdin
```

The token is stored in the OS keychain under the profile name. In CI/headless
environments where the keychain is unavailable, set `BYTEDESK_ACCESS_TOKEN`
instead; it takes precedence over the keychain.

## auth status [--check]

**WHEN**: before a command that needs credentials.
`--check` calls `GET /api/v1/user/profile` and reports `username`, `uid`,
`currentOrganization`. Without it, no network request is made and an
unauthenticated state still exits 0 with `authenticated:false`.

## auth logout [--local]

**WHEN**: done, or switching accounts. Revokes server-side
(`POST /api/v1/user/logout`) then clears the keychain. If revocation fails the
local secret is still cleared and `serverRevoked:false` is reported with the
error — never a false success.
