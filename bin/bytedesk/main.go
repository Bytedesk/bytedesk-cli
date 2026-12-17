// bytedesk-cli is the command line interface for the bytedesk customer
// service platform.
//
// License: AGPL-3.0
package main

import (
	"os"

	"github.com/Bytedesk/bytedesk-cli/cmd"
)

func main() {
	os.Exit(cmd.Execute())
}
