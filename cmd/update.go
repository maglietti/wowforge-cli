/*
Copyright © 2023 Massimo Triassi <contact@triassi.ca>
*/
package cmd

import (
	"errors"
	"fmt"

	"github.com/m-triassi/wowforge-cli/internal/state"
	"github.com/spf13/cobra"
)

// updateCmd represents the update command
var updateCmd = &cobra.Command{
	Use:   "update",
	Short: "Update all tracked addons",
	Long: `Fetches the latest version of all addons currently being tracked by wowforge-cli.
Simply run the command and all files will be downloaded and unpacked.
`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		dest, err := installDir()
		if err != nil {
			return err
		}
		addons, err := state.Load()
		if err != nil {
			return err
		}

		out, errOut := cmd.OutOrStdout(), cmd.ErrOrStderr()
		client := newClient()
		failed := 0
		for _, id := range state.SortedIDs(addons) {
			entry, err := installLatest(out, client, dest, id, addons[id])
			if errors.Is(err, errNoCompatibleFile) {
				fmt.Fprintf(out, "No compatible file found for addon %d, skipping.\n", id)
				continue
			}
			if err != nil {
				fmt.Fprintln(errOut, "error:", err)
				failed++
				continue
			}
			addons[id] = entry
			if err := state.Save(addons); err != nil {
				return err
			}
		}

		if failed > 0 {
			return fmt.Errorf("%d of %d addons failed to update", failed, len(addons))
		}
		return nil
	},
}

func init() {
	rootCmd.AddCommand(updateCmd)
}
