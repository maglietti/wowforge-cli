/*
Copyright © 2023 Massimo Triassi <contact@triassi.ca>
*/
package cmd

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/m-triassi/wowforge-cli/internal/state"
	"github.com/m-triassi/wowforge-cli/internal/ui"
	"github.com/m-triassi/wowforge-cli/pkg/curseforge"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// errNoCompatibleFile marks an addon with no file for the configured flavor.
var errNoCompatibleFile = errors.New("no compatible file")

// addCmd represents the add command
var addCmd = &cobra.Command{
	Use:   "add <addon id>",
	Short: "Add an addon to your list of tracked addons. ",
	Long: `Add an addon to your list of used addons. This wll immediately download and track
the addon of your choosing. The addon ID can be found under the "Project ID" heading in the "About Project" section of an 
addon's description

Be sure to only pass 1 addon id per addition. If you pass the id of an already tracked addon this command will simply 
update that addon in isolation.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseID(args[0])
		if err != nil {
			return err
		}
		dest, err := installDir()
		if err != nil {
			return err
		}
		addons, err := state.Load()
		if err != nil {
			return err
		}

		client := newClient()
		file, err := latestFile(client, id)
		if err != nil {
			return err
		}
		p := ui.New(cmd.OutOrStdout(), cmd.ErrOrStderr())
		entry, err := installFile(p, client, dest, id, file, addons[id])
		if err != nil {
			return err
		}
		addons[id] = entry
		return state.Save(addons)
	},
}

// latestFile returns the newest file of addon id that is compatible with
// the configured flavor.
func latestFile(client *curseforge.Client, id int) (curseforge.File, error) {
	files, err := client.GetFiles(id)
	if err != nil {
		return curseforge.File{}, fmt.Errorf("could not fetch files for addon %d: %w", id, err)
	}
	flavor := viper.GetString("flavor")
	file := client.NegotiateFile(files, flavor)
	if file.Id == 0 {
		return curseforge.File{}, fmt.Errorf("%w for addon %d and flavor %q", errNoCompatibleFile, id, flavor)
	}
	return file, nil
}

// installFile downloads and unpacks file, and returns entry updated with the
// file details, installed folders, and a name resolved from the TOC files.
func installFile(p *ui.Printer, client *curseforge.Client, dest string, id int, file curseforge.File, entry state.Addon) (state.Addon, error) {
	p.Header("Downloading %s", file.Filename)
	downloaded, err := client.DownloadFile(id, file)
	if err != nil {
		return entry, err
	}

	folders, err := client.InstallAddon(downloaded, dest)
	if err != nil {
		return entry, fmt.Errorf("could not install addon %d into %s: %w", id, dest, err)
	}
	// The zip is no longer needed; anything left behind is only temp data.
	_ = os.Remove(downloaded.Location)

	entry.FileID = file.Id
	entry.FileName = file.Filename
	entry.Version = file.DisplayName
	entry.FileDate = file.DateCreated.UTC().Format(time.RFC3339Nano)
	entry.Folders = folders
	entry.SetName(state.ResolveName(dest, folders))

	p.Header("Installing %s (%s)", joinNonEmpty(displayName(id, entry), entry.Version), ui.Plural(len(folders), "folder"))
	return entry, nil
}

// joinNonEmpty joins the non-empty parts with spaces.
func joinNonEmpty(parts ...string) string {
	kept := parts[:0:0]
	for _, part := range parts {
		if part != "" {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, " ")
}

func init() {
	rootCmd.AddCommand(addCmd)
}
