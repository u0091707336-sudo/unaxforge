package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestModValidation(t *testing.T) {
	if n := len(catalogMods()); n != 4 {
		t.Fatalf("catalog: %d", n)
	}
	for _, bad := range []string{
		`{"id":"../x","name":"a","theme":{}}`,
		`{"id":"a","name":"a","theme":{"accent":"red;}"}}`,
		`{"id":"a","name":"a","theme":{"heroImage":"https://evil/x.png"}}`,
		`{"id":"a","name":"a","panels":[{"title":"t","links":[{"label":"l","url":"file:///c:/windows/system32/calc.exe"}]}]}`,
		`{"id":"a","name":"a","panels":[{"title":"t","links":[{"label":"l","url":"steam://run/1"}]}]}`,
		`not json`,
	} {
		if _, err := parseMod([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestModLifecycle(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	data = store{}
	load()
	h := handler("s", make(chan int, 4))
	post := func(path, body string) int {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Host = "127.0.0.1:1"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	post("/api/modInstall?t=s&id=tema-lava", "")
	post("/api/modLoad?t=s", `{"id":"otro","name":"Otro","theme":{"accent":"#ffffff"}}`)
	if data.Mods["tema-lava"] || !data.Mods["otro"] || len(installedMods()) != 2 {
		t.Fatalf("only one theme should be active: %v", data.Mods)
	}
	post("/api/modInstall?t=s&id=minecraft-companion", "")
	if post("/api/link?t=s&id=minecraft-companion&p=0&n=0", "") != 200 || post("/api/link?t=s&id=minecraft-companion&p=0&n=99", "") != 400 {
		t.Fatal("links")
	}
	post("/api/modRemove?t=s&id=otro", "")
	if len(installedMods()) != 2 || post("/api/modLoad?t=s", "x") != 400 {
		t.Fatal("remove / invalid")
	}
}

