/*
Copyright © 2023 Massimo Triassi <contact@triassi.ca>
*/
package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/m-triassi/wowforge-cli/internal/state"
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

		entry, err := installLatest(cmd.OutOrStdout(), newClient(), dest, id, addons[id])
		if err != nil {
			return err
		}
		addons[id] = entry
		return state.Save(addons)
	},
}

// installLatest downloads and unpacks the newest file of addon id that is
// compatible with the configured flavor, and returns entry updated with the
// file details, installed folders, and a name resolved from the TOC files.
func installLatest(w io.Writer, client *curseforge.Client, dest string, id int, entry state.Addon) (state.Addon, error) {
	files, err := client.GetFiles(id)
	if err != nil {
		return entry, fmt.Errorf("could not fetch files for addon %d: %w", id, err)
	}

	flavor := viper.GetString("flavor")
	negotiated := client.NegotiateFile(files, flavor)
	if negotiated.Id == 0 {
		return entry, fmt.Errorf("%w for addon %d and flavor %q", errNoCompatibleFile, id, flavor)
	}

	fmt.Fprintf(w, "Downloading: %s... ", negotiated.Filename)
	file, err := client.DownloadFile(id, negotiated)
	if err != nil {
		fmt.Fprintln(w)
		return entry, err
	}

	fmt.Fprint(w, "Unpacking... ")
	folders, err := client.InstallAddon(file, dest)
	if err != nil {
		fmt.Fprintln(w)
		return entry, fmt.Errorf("could not install addon %d into %s: %w", id, dest, err)
	}
	// The zip is no longer needed; anything left behind is only temp data.
	_ = os.Remove(file.Location)

	entry.FileID = file.Id
	entry.FileName = file.Filename
	entry.Version = file.DisplayName
	entry.FileDate = file.DateCreated.UTC().Format(time.RFC3339Nano)
	entry.Folders = folders
	entry.SetName(state.ResolveName(dest, folders))

	fmt.Fprint(w, "[INSTALLED]\n")
	return entry, nil
}

func init() {
	rootCmd.AddCommand(addCmd)
}
