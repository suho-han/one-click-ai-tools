package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/suho-han/one-click-ai-tools/internal/usage"
	"golang.org/x/term"
)

var reconnectAntigravityUsage = usage.ReconnectAntigravityUsage
var reconnectStdinIsTerminal = func() bool { return term.IsTerminal(int(os.Stdin.Fd())) }

var usageReconnectCmd = &cobra.Command{
	Use:   "reconnect antigravity",
	Short: "Authenticate Antigravity and refresh its cached usage",
	Long:  "Run agy --print /usage interactively and cache the result. May open a browser or ask for an authorization code. Automatic usage and menubar polls only read this cache.",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 || args[0] != "antigravity" {
			return fmt.Errorf("usage: oct usage reconnect antigravity")
		}
		return nil
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		if !reconnectStdinIsTerminal() {
			return fmt.Errorf("run `oct usage reconnect antigravity` in a terminal; authentication may require input")
		}
		result := reconnectAntigravityUsage(cmd.Context())
		if result.Status != "ok" {
			return fmt.Errorf("%s", result.Message)
		}
		fmt.Fprintln(cmd.OutOrStdout(), "Antigravity usage cache refreshed; automatic polls will read the cache. Run this command again to refresh it.")
		return nil
	},
}

func init() { usageCmd.AddCommand(usageReconnectCmd) }
