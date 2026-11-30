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
	"os/signal"
	"path/filepath"
	"strconv"

	"github.com/m-triassi/wowforge-cli/internal/state"
	"github.com/m-triassi/wowforge-cli/internal/ui"
	"github.com/m-triassi/wowforge-cli/pkg/curseforge"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var cfgFile string

// configErr holds a config read failure other than "file not found", so
// commands refuse to run (and overwrite the file) instead of panicking.
var configErr error

// errReported marks a failure that a command already printed (such as the
// per-addon errors in a batch run), so Execute exits 1 without repeating it.
var errReported = errors.New("already reported")

const version = "v1.5.0"

// rootCmd represents the base command when called without any subcommands
var rootCmd = &cobra.Command{
	Use:     "wowforge-cli",
	Version: version,
	Short:   "A light installer for fetching your latest addons for WoW",
	Long: `wowforge-cli is a light-weight command line utility that can fetch the latest versions
of your chosen addons. It maintains a list of tracked addons for you, and allows you to update them
all together.
`,
	SilenceUsage:  true,
	SilenceErrors: true,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		return configErr
	},
}

// Execute adds all child commands to the root command and sets flags appropriately.
// This is called by main.main(). It only needs to happen once to the rootCmd.
func Execute() {
	// The first Ctrl-C cancels the command context so a download can stop
	// cleanly; after that, signal handling is reset so a second Ctrl-C
	// exits immediately.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	go func() {
		<-ctx.Done()
		stop()
	}()

	err := rootCmd.ExecuteContext(ctx)
	stop()
	if err != nil {
		if errors.Is(err, context.Canceled) {
			err = errors.New("interrupted")
		}
		if !errors.Is(err, errReported) {
			ui.New(rootCmd.OutOrStdout(), rootCmd.ErrOrStderr()).Error("%v", err)
		}
		os.Exit(1)
	}
}

func init() {
	cobra.OnInitialize(initConfig)
	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default is $HOME/.wowforge-cli.json)")
}

func initConfig() {
	configErr = nil
	if cfgFile != "" {
		// Use config file from the flag.
		viper.SetConfigFile(cfgFile)
	} else {
		//Find home directory.
		home, err := os.UserHomeDir()
		cobra.CheckErr(err)

		// Search config in home directory with name ".wowforge-cli" (without extension).
		viper.SetConfigName(".wowforge-cli")
		viper.SetConfigType("json")
		viper.AddConfigPath(home)

		// On first run no file exists yet, so name it explicitly; otherwise
		// viper.ConfigFileUsed() is empty and nothing can be written.
		defer func() {
			if viper.ConfigFileUsed() == "" {
				viper.SetConfigFile(filepath.Join(home, ".wowforge-cli.json"))
			}
		}()
	}

	viper.AutomaticEnv()

	if err := viper.ReadInConfig(); err != nil {
		var notFound viper.ConfigFileNotFoundError
		if errors.As(err, &notFound) || errors.Is(err, fs.ErrNotExist) {
			return
		}
		configErr = fmt.Errorf("could not read config file: %w", err)
	}
}

// parseID parses an addon ID argument, which must be a positive integer.
func parseID(arg string) (int, error) {
	id, err := strconv.Atoi(arg)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("addon ID must be a positive integer, got %q", arg)
	}
	return id, nil
}

// installDir returns the configured AddOns folder.
func installDir() (string, error) {
	dir := viper.GetString("install")
	if dir == "" {
		return "", errors.New(`install path is not set; run: wowforge-cli set --install "<path to Interface/AddOns>"`)
	}
	return dir, nil
}

// newClient returns a CurseForge client that downloads into
// <download-dir>/wowforge-cli, or <os.TempDir()>/wowforge-cli when
// download-dir is not set. It is a variable so command tests can point the
// client at an httptest.Server.
var newClient = func() *curseforge.Client {
	client := curseforge.NewClient()
	if dir := viper.GetString("download-dir"); dir != "" {
		client.DownloadPath = filepath.Join(dir, "wowforge-cli")
	}
	return client
}

// displayName is the addon's stored name, or "addon <id>" when none is known.
func displayName(id int, a state.Addon) string {
	if a.Name == "" {
		return fmt.Sprintf("addon %d", id)
	}
	return a.Name
}

// errorLabel names an addon in an error line: "<name> (<id>)", or
// "addon <id>" when no name is known.
func errorLabel(id int, a state.Addon) string {
	if a.Name == "" {
		return fmt.Sprintf("addon %d", id)
	}
	return fmt.Sprintf("%s (%d)", a.Name, id)
}
