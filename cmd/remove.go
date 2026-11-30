/*
Copyright © 2023 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"fmt"
	"strings"

	"github.com/m-triassi/wowforge-cli/internal/files"
	"github.com/m-triassi/wowforge-cli/internal/state"
	"github.com/spf13/cobra"
)

// removeCmd represents the remove command
var removeCmd = &cobra.Command{
	Use:   "remove <addon id>",
	Short: "Remove the specified addon from game install",
	Long: `Removes the passed addon id from the tracked list of addons, and attempts to delete
the associated files for that addon. Folders that another tracked addon also
installed (shared libraries such as Ace3) are kept.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseID(args[0])
		if err != nil {
			return err
		}
		addons, err := state.Load()
		if err != nil {
			return err
		}

		out := cmd.OutOrStdout()
		entry, ok := addons[id]
		if !ok {
			return fmt.Errorf("addon %d is not installed", id)
		}
		if len(entry.Folders) == 0 {
			fmt.Fprintf(out, "No installed folders are recorded for addon %d. Run \"update\" first so its files can be tracked and removed.\n", id)
			return nil
		}
		installPath, err := installDir()
		if err != nil {
			return err
		}

		delete(addons, id)
		for _, folder := range entry.Folders {
			if owners := state.Owners(addons, folder); len(owners) > 0 {
				labels := make([]string, len(owners))
				for i, owner := range owners {
					labels[i] = addons[owner].Label(owner)
				}
				fmt.Fprintf(out, "Kept: %s (also used by %s)\n", folder, strings.Join(labels, ", "))
				continue
			}

			path, err := filesystem.AddonPath(installPath, folder)
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "Deleting: %s... ", folder)
			if err := filesystem.Delete(path); err != nil {
				fmt.Fprintln(out)
				return err
			}
			fmt.Fprint(out, "[DELETED]\n")
		}

		return state.Save(addons)
	},
}

func init() {
	rootCmd.AddCommand(removeCmd)
}
