package cli

import (
	"github.com/spf13/cobra"
	"github.com/udaken/go-ccusage/internal/mcp"
)

func newMCPCmd() *cobra.Command {
	var transport string
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Run as an MCP server over stdio",
		RunE: func(cmd *cobra.Command, args []string) error {
			if transport != "stdio" {
				cmd.PrintErrf("only --type stdio is supported (got %q)\n", transport)
			}
			return mcp.ServeStdio()
		},
	}
	cmd.Flags().StringVarP(&transport, "type", "t", "stdio", "Transport: stdio")
	return cmd
}
