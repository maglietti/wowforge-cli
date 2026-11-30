/*
Copyright © 2023 Massimo Triassi <contact@triassi.ca>
*/
package cmd

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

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
		label := func(id int) string { return errorLabel(id, addons[id]) }
		fetched, failed, err := fetchAll(cmd.Context(), p, client, []download{{id: id, file: file}}, label)
		if err != nil {
			return err
		}
		if failed > 0 {
			return errReported
		}

		entry, err := installDownloaded(p, client, dest, id, fetched[0].file, addons[id])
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

// download is one addon file to fetch; after fetching, file.Location is set.
type download struct {
	id   int
	file curseforge.File
}

// fetchAll is the fetch phase: it downloads each file in turn with a
// progress row. A failed download prints "Error: <label>: <reason>" right
// after its row, is counted in failed, and the rest continue. If ctx is
// cancelled, every zip fetched so far is deleted and the context error is
// returned.
func fetchAll(ctx context.Context, p *ui.Printer, client *curseforge.Client, downloads []download, label func(id int) string) (fetched []download, failed int, err error) {
	p.Header("Fetching %s", ui.Plural(len(downloads), "download"))

	nameWidth := 0
	for _, d := range downloads {
		nameWidth = max(nameWidth, utf8.RuneCountInString(d.file.Filename))
	}

	for _, d := range downloads {
		row := p.StartProgress(d.file.Filename, nameWidth)
		got, err := client.Download(ctx, d.id, d.file, row.Update)
		if err != nil {
			row.Fail()
			if ctx.Err() != nil {
				for _, f := range fetched {
					_ = os.Remove(f.file.Location)
				}
				return nil, 0, ctx.Err()
			}
			p.Error("%s: %v", label(d.id), err)
			failed++
			continue
		}
		row.Done()
		d.file = got
		fetched = append(fetched, d)
	}
	return fetched, failed, nil
}

// installDownloaded is the install phase for one addon: it unpacks the
// downloaded zip, deletes it, and returns entry updated with the file
// details, installed folders, and a name resolved from the TOC files.
func installDownloaded(p *ui.Printer, client *curseforge.Client, dest string, id int, file curseforge.File, entry state.Addon) (state.Addon, error) {
	folders, err := client.InstallAddon(file, dest)
	// The zip is no longer needed either way; leftovers are only temp data.
	_ = os.Remove(file.Location)
	if err != nil {
		return entry, fmt.Errorf("could not install addon %d into %s: %w", id, dest, err)
	}

	entry.FileID = file.Id
	entry.FileName = file.Filename
	entry.Version = file.DisplayName
	entry.FileDate = file.DateCreated.UTC().Format(time.RFC3339Nano)
	entry.Folders = folders
	entry.RefreshName(state.ResolveName(dest, folders, file.Filename))

	p.Header("Installing %s", joinNonEmpty(displayName(id, entry), entry.Version))
	primary := filepath.Join(dest, state.PrimaryFolder(dest, folders, file.Filename))
	p.Line("%s: %s, %s", primary, ui.Plural(len(folders), "folder"), ui.Size(folderSize(dest, folders)))
	return entry, nil
}

// folderSize is the total size of the regular files in the given folders.
func folderSize(dest string, folders []string) int64 {
	var total int64
	for _, folder := range folders {
		_ = filepath.WalkDir(filepath.Join(dest, folder), func(_ string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return nil
			}
			if info, err := d.Info(); err == nil {
				total += info.Size()
			}
			return nil
		})
	}
	return total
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
