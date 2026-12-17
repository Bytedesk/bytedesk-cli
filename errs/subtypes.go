// Subtype is a stable lowercase-with-underscores identifier within a Category.
//
// License: AGPL-3.0
package errs

// Subtype is a wire-stable identifier. Renaming one is a breaking change.
type Subtype string

// CategoryValidation subtypes
const (
	SubtypeMissingArgument   Subtype = "missing_argument"
	SubtypeInvalidArgument   Subtype = "invalid_argument"
	SubtypeUnsafeFilePath    Subtype = "unsafe_file_path"
	SubtypeUnsupportedFormat Subtype = "unsupported_format"
)

// CategoryAuthentication subtypes
const (
	SubtypeNoCredentials Subtype = "no_credentials"
	SubtypeTokenExpired  Subtype = "token_expired"
	SubtypeTokenRejected Subtype = "token_rejected"
	SubtypeLoginRequired Subtype = "login_required"
)

// CategoryAuthorization subtypes
const (
	SubtypePermissionDenied Subtype = "permission_denied"
)

// CategoryConfig subtypes
const (
	SubtypeProfileNotFound Subtype = "profile_not_found"
	SubtypeServerNotSet    Subtype = "server_not_set"
	SubtypeInvalidConfig   Subtype = "invalid_config"
)

// CategoryNetwork subtypes
const (
	SubtypeDNSFailure        Subtype = "dns_failure"
	SubtypeConnectionRefused Subtype = "connection_refused"
	SubtypeTimeout           Subtype = "timeout"
	SubtypeTLS               Subtype = "tls"
)

// CategoryAPI subtypes
const (
	SubtypeHTTPError      Subtype = "http_error"
	SubtypeBusinessError  Subtype = "business_error"
	SubtypeUnknownCode    Subtype = "unknown_code"
	SubtypeRateLimited    Subtype = "rate_limited"
	SubtypeDecodingFailed Subtype = "decoding_failed"
)

// CategoryPolicy subtypes
const (
	SubtypeInsecureTransport Subtype = "insecure_transport"
	SubtypeHostNotAllowed    Subtype = "host_not_allowed"
	SubtypeRedirectBlocked   Subtype = "redirect_blocked"
)

// CategoryInternal subtypes
const (
	SubtypeInternal Subtype = "internal"
)

// CategoryConfirmation subtypes
const (
	SubtypeConfirmationRequired Subtype = "confirmation_required"
)

// declared is the closed set of valid Subtype values.
var declared = map[Subtype]bool{
	SubtypeMissingArgument: true, SubtypeInvalidArgument: true, SubtypeUnsafeFilePath: true, SubtypeUnsupportedFormat: true,
	SubtypeNoCredentials: true, SubtypeTokenExpired: true, SubtypeTokenRejected: true, SubtypeLoginRequired: true,
	SubtypePermissionDenied: true,
	SubtypeProfileNotFound:  true, SubtypeServerNotSet: true, SubtypeInvalidConfig: true,
	SubtypeDNSFailure: true, SubtypeConnectionRefused: true, SubtypeTimeout: true, SubtypeTLS: true,
	SubtypeHTTPError: true, SubtypeBusinessError: true, SubtypeUnknownCode: true, SubtypeRateLimited: true, SubtypeDecodingFailed: true,
	SubtypeInsecureTransport: true, SubtypeHostNotAllowed: true, SubtypeRedirectBlocked: true,
	SubtypeInternal:             true,
	SubtypeConfirmationRequired: true,
}

// IsDeclared reports whether s is in the closed subtype set.
func IsDeclared(s Subtype) bool { return declared[s] }
