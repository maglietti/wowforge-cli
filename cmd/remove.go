/*
Copyright © 2023 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"fmt"
	"strings"

	"github.com/m-triassi/wowforge-cli/internal/files"
	"github.com/m-triassi/wowforge-cli/internal/state"
	"github.com/m-triassi/wowforge-cli/internal/ui"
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

		p := ui.New(cmd.OutOrStdout(), cmd.ErrOrStderr())
		entry, ok := addons[id]
		if !ok {
			return fmt.Errorf("addon %d is not installed", id)
		}
		if len(entry.Folders) == 0 {
			p.Warn("no installed folders are recorded for %s. Run \"update\" first so its files can be tracked and removed.", errorLabel(id, entry))
			return nil
		}
		installPath, err := installDir()
		if err != nil {
			return err
		}

		// Split folders into those to delete and those another tracked addon
		// still uses, so the header can show the real count.
		delete(addons, id)
		var remove, kept []string
		var keptBy []string
		for _, folder := range entry.Folders {
			owners := state.Owners(addons, folder)
			if len(owners) == 0 {
				remove = append(remove, folder)
				continue
			}
			labels := make([]string, len(owners))
			for i, owner := range owners {
				labels[i] = addons[owner].Label(owner)
			}
			kept = append(kept, folder)
			keptBy = append(keptBy, strings.Join(labels, ", "))
		}

		paths := make([]string, len(remove))
		for i, folder := range remove {
			if paths[i], err = filesystem.AddonPath(installPath, folder); err != nil {
				return err
			}
		}

		p.Header("Uninstalling %s (%s)", displayName(id, entry), ui.Plural(len(remove), "folder"))
		for _, path := range paths {
			if err := filesystem.Delete(path); err != nil {
				return err
			}
		}
		for i, folder := range kept {
			p.Line("Kept %s (also used by %s)", folder, keptBy[i])
		}

		return state.Save(addons)
	},
}

func init() {
	rootCmd.AddCommand(removeCmd)
}
