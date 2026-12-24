package cmd

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

var (
	configListJSON          bool
	configUpdatePayloadFlag string
)

var configUpdateCmd = &cobra.Command{
	Use:   "update",
	Short: "Update configuration from a machine-readable payload",
	Long: `Apply a JSON configuration payload (same key names as config list --json).

Use --payload - to read the payload from stdin.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		raw := configUpdatePayloadFlag
		if raw == "-" {
			data, err := io.ReadAll(cmd.InOrStdin())
			if err != nil {
				return fmt.Errorf("failed to read payload from stdin: %w", err)
			}
			raw = string(data)
		}

		payload, err := parseConfigUpdatePayload(raw)
		if err != nil {
			return err
		}
		if err := applyConfigUpdateAndSave(payload); err != nil {
			return err
		}
		fmt.Fprintln(cmd.OutOrStdout(), "Config updated.")
		return nil
	},
}

func init() {
	configListCmd.Flags().BoolVar(&configListJSON, "json", false, "print configuration as JSON")

	configUpdateCmd.Flags().StringVar(&configUpdatePayloadFlag, "payload", "", "configuration update JSON payload ('-' reads stdin)")
	configCmd.AddCommand(configUpdateCmd)
}
