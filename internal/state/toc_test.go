package state

import "testing"

func TestCleanTitle(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"Details! Damage Meter", "Details! Damage Meter"},
		{"|cffffaa00Details!|r Damage Meter", "Details! Damage Meter"},
		{"|cFF00FF00Deadly|r |cffFFFFFFBoss Mods|r", "Deadly Boss Mods"},
		{"|TInterface\\Icons\\INV_Misc_Bag_08:16|t Bagnon", "Bagnon"},
		{"  WeakAuras   2 ", "WeakAuras 2"},
	}
	for _, tt := range tests {
		if got := CleanTitle(tt.in); got != tt.want {
			t.Errorf("CleanTitle(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestResolveName_ReadsTOCTitle(t *testing.T) {
	install := t.TempDir()
	// Byte order mark and CRLF line endings, as some authors ship them.
	writeTOC(t, install, "Bagnon", "Bagnon.toc", "\ufeff## Interface: 110200\r\n## Title: |cff00ff00Bagnon|r\r\n## Notes: Bags\r\n")

	name, source := ResolveName(install, []string{"Bagnon"})
	if name != "Bagnon" || source != SourceTOC {
		t.Errorf("ResolveName = %q (%s), want Bagnon (toc)", name, source)
	}
}

func TestResolveName_FlavorTOC(t *testing.T) {
	install := t.TempDir()
	writeTOC(t, install, "Questie", "Questie_Vanilla.toc", "## Title: Questie Vanilla\n")
	writeTOC(t, install, "Questie", "Questie_Mainline.toc", "## Title: Questie\n")

	// Alphabetically first flavor TOC wins when there is no Questie.toc.
	name, source := ResolveName(install, []string{"Questie"})
	if name != "Questie" || source != SourceTOC {
		t.Errorf("ResolveName = %q (%s), want Questie (toc)", name, source)
	}

	writeTOC(t, install, "Questie", "Questie.toc", "## Title: Questie Generic\n")
	if name, _ := ResolveName(install, []string{"Questie"}); name != "Questie Generic" {
		t.Errorf("ResolveName = %q, want the exact <folder>.toc to win", name)
	}
}

func TestResolveName_FallsBackToFolder(t *testing.T) {
	name, source := ResolveName(t.TempDir(), []string{"DBM-Core"})
	if name != "DBM-Core" || source != SourceFolder {
		t.Errorf("ResolveName = %q (%s), want DBM-Core (folder)", name, source)
	}
	if name, source := ResolveName(t.TempDir(), nil); name != "" || source != "" {
		t.Errorf("ResolveName(no folders) = %q (%s), want empty", name, source)
	}
}

func TestPrimaryFolder(t *testing.T) {
	t.Run("prefix of every other folder", func(t *testing.T) {
		got := PrimaryFolder(t.TempDir(), []string{"Details_DataStorage", "Details", "Details_EncounterDetails"})
		if got != "Details" {
			t.Errorf("PrimaryFolder = %q, want Details", got)
		}
	})

	t.Run("folder without dependencies", func(t *testing.T) {
		install := t.TempDir()
		writeTOC(t, install, "Alpha_Plugin", "Alpha_Plugin.toc", "## Title: Plugin\n## Dependencies: Main\n")
		writeTOC(t, install, "Main", "Main_Mainline.toc", "## Title: Main\n")
		writeTOC(t, install, "Zed", "Zed.toc", "## Title: Zed\n## RequiredDeps: Main\n")
		// No folder is a prefix of the others, and Main is not first
		// alphabetically, so only the dependency rule picks it.
		got := PrimaryFolder(install, []string{"Zed", "Alpha_Plugin", "Main"})
		if got != "Main" {
			t.Errorf("PrimaryFolder = %q, want Main", got)
		}
	})

	t.Run("alphabetical fallback", func(t *testing.T) {
		got := PrimaryFolder(t.TempDir(), []string{"Zeta", "Alpha", "Mu"})
		if got != "Alpha" {
			t.Errorf("PrimaryFolder = %q, want Alpha", got)
		}
	})
}
