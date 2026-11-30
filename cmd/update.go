/*
Copyright © 2023 Massimo Triassi <contact@triassi.ca>
*/
package cmd

import (
	"errors"
	"fmt"

	"github.com/m-triassi/wowforge-cli/internal/state"
	"github.com/m-triassi/wowforge-cli/internal/ui"
	"github.com/m-triassi/wowforge-cli/pkg/curseforge"
	"github.com/spf13/cobra"
)

// updateCmd represents the update command
var updateCmd = &cobra.Command{
	Use:   "update",
	Short: "Update all tracked addons",
	Long: `Checks every tracked addon for a newer file compatible with your flavor, lists what
will change, then downloads and unpacks only the addons that are out of date.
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

		p := ui.New(cmd.OutOrStdout(), cmd.ErrOrStderr())
		if len(addons) == 0 {
			p.Line("No addons are tracked. Add one with \"wowforge-cli add <addon id>\".")
			return nil
		}

		// Pass 1: find the newest compatible file for every addon.
		var plan []download
		upToDate, skipped, failed := 0, 0, 0
		client := newClient()
		// Checking makes one request per addon, so say so before the pause.
		p.Header("Checking %s for updates", ui.Plural(len(addons), "addon"))
		for _, id := range state.SortedIDs(addons) {
			entry := addons[id]
			file, err := latestFile(client, id)
			switch {
			case errors.Is(err, errNoCompatibleFile):
				p.Warn("%s has no file for the configured flavor, skipping", errorLabel(id, entry))
				skipped++
			case err != nil:
				p.Error("%s: %v", errorLabel(id, entry), err)
				failed++
			case entry.FileID == file.Id:
				upToDate++
			default:
				plan = append(plan, download{id: id, file: file})
			}
		}

		if len(plan) == 0 && failed == 0 && skipped == 0 {
			if upToDate == 1 {
				p.Line("1 addon is up to date.")
			} else {
				p.Line("All %d addons are up to date.", upToDate)
			}
			return nil
		}

		// Pass 2: show the plan, then install.
		if len(plan) > 0 {
			p.Header("Upgrading %d outdated %s:", len(plan), pluralWord(len(plan), "addon"))
			for _, u := range plan {
				entry := addons[u.id]
				p.Line("%s %s -> %s", displayName(u.id, entry), installedVersion(entry), versionOf(u.file))
			}
		}

		upgraded := 0
		if len(plan) > 0 {
			// Pass 3: fetch every download, then install what arrived.
			label := func(id int) string { return errorLabel(id, addons[id]) }
			fetched, fetchFailed, err := fetchAll(cmd.Context(), p, client, plan, label)
			if err != nil {
				return err
			}
			failed += fetchFailed
			plan = fetched
		}
		for _, u := range plan {
			entry, err := installDownloaded(p, client, dest, u.id, u.file, addons[u.id])
			if err != nil {
				p.Error("%s: %v", errorLabel(u.id, addons[u.id]), err)
				failed++
				continue
			}
			addons[u.id] = entry
			upgraded++
			if err := state.Save(addons); err != nil {
				return err
			}
		}

		summary := fmt.Sprintf("Upgraded %d, up to date %d, failed %d", upgraded, upToDate, failed)
		if skipped > 0 {
			summary += fmt.Sprintf(", skipped %d", skipped)
		}
		p.Line("%s", summary)

		if failed > 0 {
			return errReported
		}
		return nil
	},
}

// installedVersion is the stored version, or "unknown" for entries saved
// before versions were tracked.
func installedVersion(a state.Addon) string {
	if a.FileID == 0 || a.Version == "" {
		return "unknown"
	}
	return a.Version
}

// versionOf is the file's display name, falling back to its file name.
func versionOf(f curseforge.File) string {
	if f.DisplayName != "" {
		return f.DisplayName
	}
	return f.Filename
}

// pluralWord returns word with an "s" added when n is not 1.
func pluralWord(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}

func init() {
	rootCmd.AddCommand(updateCmd)
}
