package cmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/viper"
)

// runCommand executes the root command against a temp config file and
// returns stdout and the command error.
func runCommand(t *testing.T, config string, args ...string) (string, error) {
	t.Helper()
	viper.Reset()
	t.Cleanup(func() {
		viper.Reset()
		cfgFile = ""
	})
	var out bytes.Buffer
	rootCmd.SetOut(&out)
	rootCmd.SetErr(&out)
	rootCmd.SetArgs(append([]string{"--config", config}, args...))
	err := rootCmd.Execute()
	return out.String(), err
}

func TestRemove_KeepsSharedFolders(t *testing.T) {
	tmp := t.TempDir()
	install := filepath.Join(tmp, "AddOns")
	for _, folder := range []string{"DBM-Core", "Ace3", "WeakAuras"} {
		if err := os.MkdirAll(filepath.Join(install, folder), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	config := filepath.Join(tmp, "config.json")
	contents := `{"schema": 2, "install": "` + install + `", "addons": {
		"3358":  {"name": "Deadly Boss Mods", "folders": ["DBM-Core", "Ace3"]},
		"65387": {"name": "WeakAuras", "folders": ["WeakAuras", "Ace3"]}
	}}`
	if err := os.WriteFile(config, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}

	out, err := runCommand(t, config, "remove", "3358")
	if err != nil {
		t.Fatalf("remove returned an error: %v\n%s", err, out)
	}

	want := "==> Uninstalling Deadly Boss Mods (1 folder)\nKept Ace3 (also used by WeakAuras 65387)\n"
	if !strings.Contains(out, want) {
		t.Errorf("output = %q, want it to contain %q", out, want)
	}
	if _, err := os.Stat(filepath.Join(install, "Ace3")); err != nil {
		t.Error("shared folder Ace3 was deleted")
	}
	if _, err := os.Stat(filepath.Join(install, "DBM-Core")); !os.IsNotExist(err) {
		t.Error("DBM-Core was not deleted")
	}

	data, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	var saved struct {
		Addons map[string]json.RawMessage `json:"addons"`
	}
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if _, ok := saved.Addons["3358"]; ok {
		t.Error("removed addon is still tracked")
	}
	if _, ok := saved.Addons["65387"]; !ok {
		t.Error("other addon is no longer tracked")
	}
}

func TestRemove_Errors(t *testing.T) {
	config := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(config, []byte(`{"schema": 2, "install": "/nowhere", "addons": {}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "not tracked", args: []string{"remove", "123"}, want: "addon 123 is not installed"},
		{name: "not a number", args: []string{"remove", "abc"}, want: "positive integer"},
		{name: "zero", args: []string{"remove", "0"}, want: "positive integer"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := runCommand(t, config, tt.args...)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want one containing %q", err, tt.want)
			}
		})
	}
}
