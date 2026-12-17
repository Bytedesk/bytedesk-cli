// Package output renders the JSON envelope contract on stdout/stderr.
//
// License: AGPL-3.0
package output

import (
	"fmt"

	"github.com/Bytedesk/bytedesk-cli/errs"
)

// Format is the requested output format.
type Format string

const (
	FormatJSON   Format = "json"
	FormatPretty Format = "pretty"
	FormatTable  Format = "table"
	FormatNDJSON Format = "ndjson"
	FormatCSV    Format = "csv"
)

// ParseFormat validates a --format value.
func ParseFormat(s string) (Format, error) {
	switch Format(s) {
	case FormatJSON, FormatPretty, FormatTable, FormatNDJSON, FormatCSV:
		return Format(s), nil
	}
	return "", errs.NewValidation(errs.SubtypeUnsupportedFormat, "format", fmt.Sprintf("unsupported format %q; use json|pretty|table|ndjson|csv", s))
}

// Envelope is the success envelope. It deliberately has no code/message fields.
type Envelope struct {
	OK   bool        `json:"ok"`
	Data interface{} `json:"data"`
	Meta *Meta       `json:"meta,omitempty"`
}

// Meta carries pagination and request metadata.
type Meta struct {
	Count     int   `json:"count"`
	Page      int   `json:"page,omitempty"`
	Size      int   `json:"size,omitempty"`
	Total     int64 `json:"total,omitempty"`
	Truncated bool  `json:"truncated,omitempty"`
}

// Page describes one page of a StablePageResult-shaped response.
type Page struct {
	Content          []interface{} `json:"content"`
	Number           int           `json:"number"`
	NumberOfElements int           `json:"numberOfElements"`
	Size             int           `json:"size"`
	TotalElements    int64         `json:"totalElements"`
	TotalPages       int           `json:"totalPages"`
}

// ErrorEnvelope is the error envelope rendered to stderr.
type ErrorEnvelope struct {
	OK    bool        `json:"ok"`
	Error interface{} `json:"error"`
}
