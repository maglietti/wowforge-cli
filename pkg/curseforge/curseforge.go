package curseforge

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const defaultAPIHost = "https://www.curseforge.com/api/v1"
const gameId = 1

var Flavors = map[string]int{
	"retail":  517,
	"classic": 67408,
	"tbc":     73246,
	"cata":    77522,
	"mop":     79434,
	"forever": 88568,
}

type Client struct {
	// APIHost is the base URL of the CurseForge website API. Tests point it
	// at an httptest.Server.
	APIHost string
	gameId  int
	// DownloadPath is the folder downloaded zips are written to. It is
	// created on first download.
	DownloadPath string
	Client       *http.Client
}

var c *Client

func init() {
	c = NewClient()
}

// NewClient returns a client for the keyless website API that downloads into
// <os.TempDir()>/wowforge-cli.
func NewClient() *Client {
	return &Client{
		APIHost:      defaultAPIHost,
		gameId:       gameId,
		DownloadPath: filepath.Join(os.TempDir(), "wowforge-cli"),
		Client:       &http.Client{},
	}
}

type File struct {
	Id                 int       `json:"id"`
	Filename           string    `json:"fileName"`
	DisplayName        string    `json:"displayName"`
	GameVersions       []string  `json:"gameVersions"`
	GameVersionTypeIds []int     `json:"gameVersionTypeIds"`
	DateCreated        time.Time `json:"dateCreated"`
	Location           string    `json:"location"`
}

type FileSet struct {
	Data []File `json:"data"`
}

func GetFiles(modId int) (FileSet, error) {
	return c.GetFiles(modId)
}

func (c *Client) GetFiles(modId int) (FileSet, error) {
	endpoint := fmt.Sprintf("/mods/%d/files", modId)
	req, err := http.NewRequest(http.MethodGet, c.APIHost+endpoint, nil)
	if err != nil {
		return FileSet{}, fmt.Errorf("could not build request for addon %d: %w", modId, err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.Client.Do(req)
	if err != nil {
		return FileSet{}, fmt.Errorf("could not reach CurseForge for addon %d: %w", modId, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return FileSet{}, fmt.Errorf("addon %d was not found on CurseForge (%s)", modId, resp.Status)
	}
	if resp.StatusCode != http.StatusOK {
		return FileSet{}, fmt.Errorf("CurseForge returned %s for addon %d", resp.Status, modId)
	}

	fileSet := FileSet{}
	if err := json.NewDecoder(resp.Body).Decode(&fileSet); err != nil {
		return FileSet{}, fmt.Errorf("could not decode the file list for addon %d: %w", modId, err)
	}
	return fileSet, nil
}

func DownloadFile(modId int, file File) (File, error) {
	return c.DownloadFile(modId, file)
}

// DownloadFile saves the file into c.DownloadPath and returns it with
// Location set. A non-200 response is an error and leaves no file behind.
func (c *Client) DownloadFile(modId int, file File) (File, error) {
	endpoint := fmt.Sprintf("/mods/%d/files/%d/download", modId, file.Id)
	if err := os.MkdirAll(c.DownloadPath, 0o755); err != nil {
		return File{}, fmt.Errorf("could not create download folder %s: %w", c.DownloadPath, err)
	}
	dest := filepath.Join(c.DownloadPath, downloadName(file))

	req, err := http.NewRequest(http.MethodGet, c.APIHost+endpoint, nil)
	if err != nil {
		return File{}, fmt.Errorf("could not build download request: %w", err)
	}
	resp, err := c.Client.Do(req)
	if err != nil {
		return File{}, fmt.Errorf("could not download %s: %w", file.Filename, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return File{}, fmt.Errorf("could not download %s: CurseForge returned %s", file.Filename, resp.Status)
	}

	out, err := os.Create(dest)
	if err != nil {
		return File{}, fmt.Errorf("could not create %s: %w", dest, err)
	}
	if _, err := io.Copy(out, resp.Body); err != nil {
		out.Close()
		os.Remove(dest)
		return File{}, fmt.Errorf("could not write %s: %w", dest, err)
	}
	if err := out.Close(); err != nil {
		os.Remove(dest)
		return File{}, fmt.Errorf("could not write %s: %w", dest, err)
	}

	file.Location = dest
	return file, nil
}

// downloadName keeps a server-supplied file name from escaping DownloadPath.
func downloadName(file File) string {
	name := filepath.Base(file.Filename)
	if name == "." || name == ".." || name == string(filepath.Separator) {
		return fmt.Sprintf("%d.zip", file.Id)
	}
	return name
}

func InstallAddon(file File, dest string) ([]string, error) {
	return c.InstallAddon(file, dest)
}

// InstallAddon unpacks the zip at file.Location into dest and returns the
// sorted top-level folder names it contained. Every entry is checked before
// anything is written, so an archive with an entry that would land outside
// dest (zip slip) is rejected without touching dest.
func (c *Client) InstallAddon(file File, dest string) ([]string, error) {
	archive, err := zip.OpenReader(file.Location)
	if err != nil {
		return nil, fmt.Errorf("could not open zip file %s: %w", file.Location, err)
	}
	defer archive.Close()

	destination, err := filepath.Abs(dest)
	if err != nil {
		return nil, fmt.Errorf("install path %q is invalid: %w", dest, err)
	}

	targets := make([]string, len(archive.File))
	folders := map[string]bool{}
	for i, entry := range archive.File {
		if !filepath.IsLocal(filepath.FromSlash(entry.Name)) {
			return nil, fmt.Errorf("zip entry %q would be written outside %s; refusing to install", entry.Name, destination)
		}
		targets[i] = filepath.Join(destination, filepath.FromSlash(entry.Name))
		if top, _, found := strings.Cut(entry.Name, "/"); found && top != "" {
			folders[top] = true
		}
	}

	for i, entry := range archive.File {
		if err := extract(entry, targets[i]); err != nil {
			return nil, err
		}
	}

	names := make([]string, 0, len(folders))
	for name := range folders {
		names = append(names, name)
	}
	slices.Sort(names)
	return names, nil
}

// extract writes one zip entry. It is a separate function so each file
// handle is closed before the next entry is opened.
func extract(entry *zip.File, target string) error {
	if entry.FileInfo().IsDir() {
		if err := os.MkdirAll(target, 0o755); err != nil {
			return fmt.Errorf("could not create folder %s: %w", target, err)
		}
		return nil
	}

	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return fmt.Errorf("could not create folder %s: %w", filepath.Dir(target), err)
	}

	src, err := entry.Open()
	if err != nil {
		return fmt.Errorf("could not read zip entry %q: %w", entry.Name, err)
	}
	defer src.Close()

	out, err := os.Create(target)
	if err != nil {
		return fmt.Errorf("could not create %s: %w", target, err)
	}
	if _, err := io.Copy(out, src); err != nil {
		out.Close()
		return fmt.Errorf("could not write %s: %w", target, err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("could not write %s: %w", target, err)
	}
	return nil
}

func NegotiateFile(files FileSet, flavor string) File {
	return c.NegotiateFile(files, flavor)
}

// NegotiateFile returns the most recently released file compatible with the
// given flavor. An unknown flavor matches any file (no filtering).
func (c *Client) NegotiateFile(files FileSet, flavor string) File {
	typeId := Flavors[flavor]
	latest := File{}
	for _, file := range files.Data {
		if typeId != 0 && !slices.Contains(file.GameVersionTypeIds, typeId) {
			continue
		}
		if file.DateCreated.After(latest.DateCreated) {
			latest = file
		}
	}
	return latest
}
