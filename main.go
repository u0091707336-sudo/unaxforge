package main

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed web
var assets embed.FS

type store struct {
	Manual []Game           `json:"manual"`
	Hidden map[string]bool  `json:"hidden"`
	Fav    map[string]bool  `json:"fav"`
	Played map[string]int64 `json:"played"`
	Mods   map[string]bool  `json:"mods"`
}

var (
	mu    sync.Mutex
	data  store
	found []Game
)

func dataFile() string {
	d, _ := os.UserConfigDir()
	return filepath.Join(d, "UnaxForge", "library.json")
}

func load() {
	if b, err := os.ReadFile(dataFile()); err == nil {
		json.Unmarshal(b, &data)
	}
	if data.Hidden == nil {
		data.Hidden = map[string]bool{}
	}
	if data.Fav == nil {
		data.Fav = map[string]bool{}
	}
	if data.Mods == nil {
		data.Mods = map[string]bool{}
	}
	if data.Played == nil {
		data.Played = map[string]int64{}
	}
}

func save() {
	os.MkdirAll(filepath.Dir(dataFile()), 0o755)
	b, _ := json.MarshalIndent(data, "", " ")
	os.WriteFile(dataFile(), b, 0o644)
}

// library must be called with mu held.
func library() []Game {
	out := []Game{}
	for _, g := range dedupe(append(append([]Game{}, data.Manual...), found...)) {
		if !data.Hidden[g.ID] {
			out = append(out, g)
		}
	}
	return out
}

func find(id string) (Game, bool) {
	for _, g := range library() {
		if g.ID == id {
			return g, true
		}
	}
	return Game{}, false
}

func reply(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"games": library(), "fav": data.Fav, "played": data.Played, "free": freeSpace(), "mods": modState()})
}

func handler(token string, clients chan int) http.Handler {
	web, _ := fs.Sub(assets, "web")
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.FS(web)))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("t") != token {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		action := strings.TrimPrefix(r.URL.Path, "/api/")
		id := r.URL.Query().Get("id")

		if action == "alive" { // open while the window is open
			w.Header().Set("Content-Type", "text/event-stream")
			w.Write([]byte(": ok\n\n"))
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			clients <- 1
			<-r.Context().Done()
			clients <- -1
			return
		}
		if action == "cover" {
			mu.Lock()
			g, ok := find(id)
			mu.Unlock()
			if ok && g.Cover != "" {
				http.ServeFile(w, r, g.Cover)
				return
			}
			http.NotFound(w, r)
			return
		}
		if action == "modExport" {
			mu.Lock()
			m, ok := findMod(installedMods(), id)
			mu.Unlock()
			if !ok {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Disposition", `attachment; filename="`+m.ID+`.ufmod"`)
			json.NewEncoder(w).Encode(m)
			return
		}
		if action == "update" {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{"current": version, "latest": latestRelease()})
			return
		}
		if action == "doUpdate" && r.Method == http.MethodPost {
			rel := latestRelease()
			if rel == nil {
				http.Error(w, "no update", http.StatusNotFound)
				return
			}
			path, err := download(rel)
			if err != nil || !startUpdate(path) {
				http.Error(w, "update failed", http.StatusBadGateway)
				return
			}
			return
		}
		if action != "games" && r.Method != http.MethodPost {
			http.Error(w, "method", http.StatusMethodNotAllowed)
			return
		}

		var scanned []Game
		var picked string
		var loaded Mod
		switch action { // slow work happens without the lock
		case "scan":
			scanned = scanAll()
		case "add":
			picked = pickExe()
		case "modLoad":
			b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxMod))
			if err == nil {
				loaded, err = parseMod(b)
			}
			if err != nil {
				http.Error(w, "invalid mod", http.StatusBadRequest)
				return
			}
		}

		mu.Lock()
		defer mu.Unlock()
		switch action {
		case "games":
		case "scan":
			found = scanned
			data.Hidden = map[string]bool{} // rescan restores hidden games
			save()
		case "add":
			if picked != "" {
				name := strings.TrimSuffix(filepath.Base(picked), filepath.Ext(picked))
				g := newGame(name, "Manual", picked, filepath.Dir(picked))
				delete(data.Hidden, g.ID)
				if _, ok := find(g.ID); !ok {
					data.Manual = append(data.Manual, g)
				}
				save()
			}
		case "launch":
			g, ok := find(id)
			if !ok || !openTarget(g.Target, g.Dir) {
				http.Error(w, "launch failed", http.StatusInternalServerError)
				return
			}
			data.Played[id] = time.Now().Unix()
			save()
		case "fav":
			data.Fav[id] = !data.Fav[id]
			save()
		case "hide":
			data.Hidden[id] = true
			save()
		case "modLoad", "modInstall":
			if action == "modInstall" {
				var ok bool
				if loaded, ok = findMod(catalogMods(), id); !ok {
					http.NotFound(w, r)
					return
				}
			}
			if addMod(loaded) != nil {
				http.Error(w, "cannot save mod", http.StatusInternalServerError)
				return
			}
			save()
		case "modToggle":
			if data.Mods[id] {
				delete(data.Mods, id)
			} else if m, ok := findMod(installedMods(), id); ok {
				enableMod(m)
			}
			save()
		case "modRemove":
			removeMod(id)
			save()
		case "link": // only links that belong to an enabled mod can be opened
			m, ok := findMod(installedMods(), id)
			p, e1 := strconv.Atoi(r.URL.Query().Get("p"))
			n, e2 := strconv.Atoi(r.URL.Query().Get("n"))
			if !ok || !data.Mods[id] || e1 != nil || e2 != nil || p < 0 || p >= len(m.Panels) || n < 0 || n >= len(m.Panels[p].Links) || !openTarget(m.Panels[p].Links[n].URL, "") {
				http.Error(w, "cannot open link", http.StatusBadRequest)
				return
			}
		default:
			http.NotFound(w, r)
			return
		}
		reply(w)
	})
	// only answer to our own address (blocks DNS rebinding)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Host, "127.0.0.1:") {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// waitForClose returns once the window has been gone for a while.
func waitForClose(clients chan int) {
	n := 0
	timer := time.NewTimer(2 * time.Minute)
	for {
		select {
		case d := <-clients:
			n += d
			timer.Stop()
			if n == 0 {
				timer = time.NewTimer(10 * time.Second)
			}
		case <-timer.C:
			if n == 0 {
				return
			}
		}
	}
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--uninstall" {
		uninstall()
		return
	}
	icon, _ := assets.ReadFile("web/icon.ico")
	if install(icon, len(os.Args) > 1 && os.Args[1] == "--update") {
		return
	}
	load()
	found = scanAll()

	b := make([]byte, 16)
	rand.Read(b)
	token := hex.EncodeToString(b)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return
	}
	clients := make(chan int)
	go http.Serve(l, handler(token, clients))
	openWindow("http://" + l.Addr().String() + "/?t=" + token)
	waitForClose(clients)
}

