package cli

import (
	"github.com/spf13/cobra"
)

// NewRootCmd builds the top-level ccusage command tree.
func NewRootCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:           "ccusage",
		Short:         "Analyze Claude Code token usage from local JSONL logs",
		SilenceUsage:  true,
		SilenceErrors: false,
	}

	daily := newDailyCmd()
	cmd.AddCommand(daily)
	cmd.AddCommand(newMonthlyCmd())
	cmd.AddCommand(newSessionCmd())
	cmd.AddCommand(newBlocksCmd())
	cmd.AddCommand(newStatuslineCmd())
	cmd.AddCommand(newMCPCmd())

	// Mirror ccusage: running without a subcommand → daily.
	cmd.RunE = daily.RunE
	cmd.Flags().AddFlagSet(daily.Flags())

	return cmd
}
