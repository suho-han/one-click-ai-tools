package cmd

import (
	"fmt"
	"strings"
	"sync"

	"github.com/spf13/cobra"
)

// helpOnlyAnnotation marks a parent command that was given a help-only RunE so
// cobra reaches its Args validator; non-runnable commands print help and exit 0
// without validating anything.
const helpOnlyAnnotation = "oct_help_only"

var installArgsValidationOnce sync.Once

// installArgsValidation makes every command that declares no Args reject
// positional arguments, so new commands get that default automatically. A
// command that takes arguments must declare Args itself or be listed here.
// It must run after all commands are registered, hence not from init.
func installArgsValidation() {
	installArgsValidationOnce.Do(func() {
		// Cobra adds the help command only during execution; add it now.
		rootCmd.InitDefaultHelpCmd()
		for _, c := range rootCmd.Commands() {
			if c.Name() == "help" && c.Args == nil {
				c.Args = cobra.ArbitraryArgs
			}
		}
		if feedbackCmd.Args == nil {
			feedbackCmd.Args = cobra.ArbitraryArgs
		}

		// The root keeps cobra's own unknown-command check, which only
		// applies while its Args is nil.
		for _, c := range rootCmd.Commands() {
			setDefaultArgs(c)
		}

		// A help-only parent has no usage line of its own, and logs no
		// telemetry, the same as when it was not runnable.
		rootCmd.SetUsageTemplate(strings.Replace(rootUsageTemplate, "{{if .Runnable}}",
			`{{if and .Runnable (not (index .Annotations "`+helpOnlyAnnotation+`"))}}`, 1))
		if preRun := rootCmd.PersistentPreRun; preRun != nil {
			rootCmd.PersistentPreRun = func(cmd *cobra.Command, args []string) {
				if !isHelpOnlyCommand(cmd) {
					preRun(cmd, args)
				}
			}
		}
	})
}

func setDefaultArgs(c *cobra.Command) {
	if c.Args == nil {
		c.Args = rejectArgs
	}
	if !c.Runnable() && c.HasSubCommands() {
		if c.Annotations == nil {
			c.Annotations = map[string]string{}
		}
		c.Annotations[helpOnlyAnnotation] = "true"
		c.RunE = func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		}
	}
	for _, child := range c.Commands() {
		setDefaultArgs(child)
	}
}

func isHelpOnlyCommand(c *cobra.Command) bool {
	return c.Annotations[helpOnlyAnnotation] == "true"
}

// rejectArgs is cobra.NoArgs plus the "Did you mean this?" hint that cobra
// gives for unknown commands on the root.
func rejectArgs(cmd *cobra.Command, args []string) error {
	err := cobra.NoArgs(cmd, args)
	if err == nil || !cmd.HasSubCommands() {
		return err
	}
	if cmd.SuggestionsMinimumDistance <= 0 {
		cmd.SuggestionsMinimumDistance = 2
	}
	suggestions := cmd.SuggestionsFor(args[0])
	if len(suggestions) == 0 {
		return err
	}
	return fmt.Errorf("%w\n\nDid you mean this?\n\t%s", err, strings.Join(suggestions, "\n\t"))
}
