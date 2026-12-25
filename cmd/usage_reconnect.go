package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/suho-han/one-click-ai-tools/internal/usage"
	"golang.org/x/term"
)

func init() {
	usageCmd.AddCommand(&cobra.Command{
		Use:       "reconnect antigravity",
		Short:     "Re-authenticate Antigravity in its interactive CLI",
		ValidArgs: []string{"antigravity"},
		Args:      cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !term.IsTerminal(int(os.Stdin.Fd())) {
				//lint:ignore ST1005 the message starts with a product name
				return fmt.Errorf("Antigravity reconnection requires an interactive terminal")
			}
			fmt.Fprintln(cmd.OutOrStdout(), "Opening agy without signing out. Sign in if prompted, then enter /exit to recheck usage on the next refresh.")
			return usage.ReconnectAntigravity(cmd.Context())
		},
	})
}
