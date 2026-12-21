package commands

import (
	"fmt"

	"github.com/spf13/cobra"
)

// addYesFlag adds --yes, which confirms what the command is about to do
func addYesFlag(cmd *cobra.Command, yes *bool, what string) {
	cmd.Flags().BoolVar(yes, "yes", false, "confirm "+what)
}

// requireYes fails, before any request, unless --yes was given; what says what would happen, as in o2 stream delete
func requireYes(yes bool, what string) error {
	if yes {
		return nil
	}
	return fmt.Errorf("%s; pass --yes to confirm", what)
}
