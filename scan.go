package main

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Game is one launchable entry.
type Game struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Source string `json:"source"`
	Target string `json:"target"` // URI, .exe, .lnk or shell:AppsFolder\...
	Dir    string `json:"dir,omitempty"`
	Cover  string `json:"-"`
	HasArt bool   `json:"art"`
}

func newGame(name, source, target, dir string) Game {
	h := sha1.Sum([]byte(source + "|" + target))
	return Game{ID: hex.EncodeToString(h[:8]), Name: name, Source: source, Target: target, Dir: dir}
}

var vdfPair = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"[ \t]+"((?:[^"\\]|\\.)*)"`)

// vdfValues returns every value of key in a Valve KeyValues file.
func vdfValues(text, key string) (out []string) {
	for _, m := range vdfPair.FindAllStringSubmatch(text, -1) {
		if strings.EqualFold(m[1], key) {
			out = append(out, strings.NewReplacer(`\\`, `\`, `\"`, `"`).Replace(m[2]))
		}
	}
	return
}

func first(s []string) string {
	if len(s) > 0 {
		return s[0]
	}
	return ""
}

var notGames = regexp.MustCompile(`(?i)redistributable|^proton |steam linux runtime|steamvr|dedicated server|\bsdk\b`)

func scanSteam(root string) (games []Game) {
	if root == "" {
		return
	}
	libs := []string{root}
	if b, err := os.ReadFile(filepath.Join(root, "steamapps", "libraryfolders.vdf")); err == nil {
		libs = append(libs, vdfValues(string(b), "path")...)
	}
	seen := map[string]bool{}
	for _, lib := range libs {
		files, _ := filepath.Glob(filepath.Join(lib, "steamapps", "appmanifest_*.acf"))
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			s := string(b)
			id, name := first(vdfValues(s, "appid")), first(vdfValues(s, "name"))
			if id == "" || name == "" || seen[id] || notGames.MatchString(name) {
				continue
			}
			seen[id] = true
			g := newGame(name, "Steam", "steam://rungameid/"+id, "")
			g.Cover = steamCover(root, id)
			games = append(games, g)
		}
	}
	return
}

func steamCover(root, id string) string {
	c := filepath.Join(root, "appcache", "librarycache")
	for _, p := range []string{
		filepath.Join(c, id, "library_600x900.jpg"),
		filepath.Join(c, id, "*", "library_600x900.jpg"),
		filepath.Join(c, id+"_library_600x900.jpg"),
		filepath.Join(c, id, "header.jpg"),
		filepath.Join(c, id+"_header.jpg"),
	} {
		if m, _ := filepath.Glob(p); len(m) > 0 {
			return m[0]
		}
	}
	return ""
}

func scanEpic(manifests string) (games []Game) {
	files, _ := filepath.Glob(filepath.Join(manifests, "*.item"))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var m struct {
			DisplayName, AppName, CatalogNamespace, CatalogItemId, InstallLocation, MainGameAppName string
			AppCategories                                                                           []string
		}
		if json.Unmarshal(b, &m) != nil || m.DisplayName == "" || m.AppName == "" {
			continue
		}
		// skip engines, plugins and DLC
		isGame := false
		for _, c := range m.AppCategories {
			isGame = isGame || c == "games"
		}
		if !isGame || (m.MainGameAppName != "" && m.MainGameAppName != m.AppName) {
			continue
		}
		if _, err := os.Stat(m.InstallLocation); err != nil {
			continue
		}
		id := url.PathEscape(m.CatalogNamespace) + "%3A" + url.PathEscape(m.CatalogItemId) + "%3A" + url.PathEscape(m.AppName)
		games = append(games, newGame(m.DisplayName, "Epic", "com.epicgames.launcher://apps/"+id+"?action=launch&silent=true", ""))
	}
	return
}

// Games that live outside the big stores, matched against the Start menu.
var known = regexp.MustCompile(`(?i)^(minecraft( launcher| for windows|: java.*)?|minecraft dungeons|minecraft legends|roblox( player)?|valorant|league of legends|teamfight tactics|legends of runeterra|genshin impact|honkai.*|zenless zone zero|wuthering waves|fortnite|overwatch.*|diablo.*|hearthstone|world of warcraft.*|starcraft.*|warcraft.*|call of duty.*|escape from tarkov|osu!.*|geometry dash|terraria|hollow knight.*|elden ring|the sims.*|(ea sports )?fc ?2\d|fifa ?2\d|apex legends|battlefield.*|grand theft auto.*|red dead redemption.*|rocket league|among us|forza .*|halo.*|sea of thieves|solitaire.*|world of tanks.*|war thunder|path of exile.*|lunar client|badlion client|tlauncher|prism launcher|curseforge)$`)

func matchStartApps(apps []startApp) (games []Game) {
	for _, a := range apps {
		if known.MatchString(strings.TrimSpace(a.Name)) {
			games = append(games, newGame(a.Name, "Windows", `shell:AppsFolder\`+a.AppID, ""))
		}
	}
	return
}

type startApp struct{ Name, AppID string }

func norm(s string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(" :-®™'.", r) {
			return -1
		}
		return r
	}, strings.ToLower(s))
}

// dedupe keeps the first entry for each name (store entries come first).
func dedupe(in []Game) []Game {
	seen := map[string]bool{}
	out := []Game{}
	for _, g := range in {
		if k := norm(g.Name); !seen[k] {
			seen[k] = true
			g.HasArt = g.Cover != ""
			out = append(out, g)
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

