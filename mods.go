package main

// Launcher mods are plain data (colours, images, link panels). They never run
// code, so loading a stranger's mod cannot execute anything on the PC.

import (
	"embed"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

//go:embed catalog
var catalogFS embed.FS

type Theme struct {
	Accent     string `json:"accent,omitempty"`
	Accent2    string `json:"accent2,omitempty"`
	Background string `json:"background,omitempty"`
	Panel      string `json:"panel,omitempty"`
	Square     bool   `json:"square,omitempty"`
	HeroImage  string `json:"heroImage,omitempty"`
	BackImage  string `json:"backImage,omitempty"`
}

type Link struct {
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	URL         string `json:"url"`
}

type Panel struct {
	Title    string `json:"title"`
	WhenGame string `json:"whenGame,omitempty"` // show only if such a game is installed
	App      string `json:"app,omitempty"`      // offer to open this program if installed
	Links    []Link `json:"links"`
}

type Mod struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Author      string  `json:"author,omitempty"`
	Description string  `json:"description,omitempty"`
	Theme       *Theme  `json:"theme,omitempty"`
	Panels      []Panel `json:"panels,omitempty"`
}

type modInfo struct {
	Mod
	Installed bool `json:"installed"`
	Enabled   bool `json:"enabled"`
}

const maxMod = 8 << 20

var (
	modID    = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)
	hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	dataImg  = regexp.MustCompile(`^data:image/(png|jpeg|webp|gif);base64,[A-Za-z0-9+/]+=*$`)
)

func parseMod(b []byte) (m Mod, err error) {
	if len(b) > maxMod || json.Unmarshal(b, &m) != nil {
		return m, errors.New("not a mod file")
	}
	if !modID.MatchString(m.ID) || strings.TrimSpace(m.Name) == "" || (m.Theme == nil && len(m.Panels) == 0) {
		return m, errors.New("incomplete mod")
	}
	if t := m.Theme; t != nil {
		for _, c := range []string{t.Accent, t.Accent2, t.Background, t.Panel} {
			if c != "" && !hexColor.MatchString(c) {
				return m, errors.New("bad colour")
			}
		}
		for _, i := range []string{t.HeroImage, t.BackImage} {
			if i != "" && !dataImg.MatchString(i) {
				return m, errors.New("bad image")
			}
		}
	}
	for _, p := range m.Panels {
		for _, l := range p.Links {
			u, err := url.Parse(l.URL)
			if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
				return m, errors.New("links must be https")
			}
		}
	}
	return m, nil
}

func modsDir() string { return filepath.Join(filepath.Dir(dataFile()), "mods") }

func readMods(files []string, read func(string) ([]byte, error)) (out []Mod) {
	for _, f := range files {
		if b, err := read(f); err == nil {
			if m, err := parseMod(b); err == nil {
				out = append(out, m)
			}
		}
	}
	return
}

func installedMods() []Mod {
	files, _ := filepath.Glob(filepath.Join(modsDir(), "*.ufmod"))
	sort.Strings(files)
	return readMods(files, os.ReadFile)
}

func catalogMods() []Mod {
	entries, _ := catalogFS.ReadDir("catalog")
	var files []string
	for _, e := range entries {
		files = append(files, "catalog/"+e.Name())
	}
	return readMods(files, catalogFS.ReadFile)
}

func findMod(list []Mod, id string) (Mod, bool) {
	for _, m := range list {
		if m.ID == id {
			return m, true
		}
	}
	return Mod{}, false
}

// enableMod turns a mod on. Only one theme can be active at a time.
func enableMod(m Mod) {
	if m.Theme != nil {
		for _, o := range installedMods() {
			if o.Theme != nil {
				delete(data.Mods, o.ID)
			}
		}
	}
	data.Mods[m.ID] = true
}

func addMod(m Mod) error {
	b, _ := json.Marshal(m)
	if err := os.MkdirAll(modsDir(), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(modsDir(), m.ID+".ufmod"), b, 0o644); err != nil {
		return err
	}
	enableMod(m)
	return nil
}

func removeMod(id string) {
	if modID.MatchString(id) {
		os.Remove(filepath.Join(modsDir(), id+".ufmod"))
		delete(data.Mods, id)
	}
}

// modState lists installed mods and the rest of the catalog.
func modState() (list []modInfo) {
	have := map[string]bool{}
	add := func(m Mod, installed bool) {
		on := installed && data.Mods[m.ID]
		if !on && m.Theme != nil { // send images only for the active theme
			t := *m.Theme
			t.HeroImage, t.BackImage = "", ""
			m.Theme = &t
		}
		list = append(list, modInfo{m, installed, on})
	}
	for _, m := range installedMods() {
		have[m.ID] = true
		add(m, true)
	}
	for _, m := range catalogMods() {
		if !have[m.ID] {
			add(m, false)
		}
	}
	return
}

