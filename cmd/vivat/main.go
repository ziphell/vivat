// Command vivat is the AI video agent CLI: generate, understand and edit
// media from the terminal or through MCP.
package main

import (
	"os"

	"github.com/vivat-ai/vivat/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:]))
}
