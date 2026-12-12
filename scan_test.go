package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func put(t *testing.T, p, s string) {
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSteamAndEpic(t *testing.T) {
	root, lib := t.TempDir(), t.TempDir()
	put(t, root+"/steamapps/libraryfolders.vdf", "\"libraryfolders\"\n{\n \"0\"\n {\n  \"path\"\t\t\""+lib+"\"\n }\n}")
	put(t, lib+"/steamapps/appmanifest_105600.acf", "\"AppState\"\n{\n\t\"appid\"\t\t\"105600\"\n\t\"name\"\t\t\"Terraria\"\n}")
	put(t, root+"/steamapps/appmanifest_228980.acf", "\"appid\" \"228980\"\n\"name\" \"Steamworks Common Redistributables\"")
	put(t, root+"/appcache/librarycache/105600/abc/library_600x900.jpg", "x")
	g := scanSteam(root)
	if len(g) != 1 || g[0].Name != "Terraria" || g[0].Target != "steam://rungameid/105600" || g[0].Cover == "" {
		t.Fatalf("steam: %+v", g)
	}
	m := t.TempDir()
	put(t, m+"/a.item", `{"DisplayName":"Game","AppName":"a","CatalogNamespace":"n","CatalogItemId":"i","InstallLocation":"`+m+`","AppCategories":["games"]}`)
	put(t, m+"/b.item", `{"DisplayName":"Engine","AppName":"b","InstallLocation":"`+m+`","AppCategories":["engines"]}`)
	if e := scanEpic(m); len(e) != 1 || e[0].Name != "Game" {
		t.Fatalf("epic: %+v", e)
	}
	apps := matchStartApps([]startApp{{"Minecraft Launcher", "a"}, {"VALORANT", "b"}, {"Calculator", "c"}, {"Steam", "d"}})
	if len(apps) != 2 {
		t.Fatalf("start apps: %+v", apps)
	}
}

func TestAPIProtected(t *testing.T) {
	h := handler("secret", make(chan int, 4))
	code := func(method, u, host string) int {
		r := httptest.NewRequest(method, u, nil)
		r.Host = host
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	for _, c := range []struct {
		method, url, host string
		want              int
	}{
		{"POST", "/api/launch?id=x", "127.0.0.1:1", http.StatusForbidden},
		{"GET", "/api/games?t=secret", "evil.com", http.StatusForbidden},
		{"GET", "/api/launch?t=secret&id=x", "127.0.0.1:1", http.StatusMethodNotAllowed},
		{"GET", "/", "127.0.0.1:1", http.StatusOK},
	} {
		if got := code(c.method, c.url, c.host); got != c.want {
			t.Errorf("%s %s: %d", c.method, c.url, got)
		}
	}
}

