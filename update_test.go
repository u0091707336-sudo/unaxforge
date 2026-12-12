package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestUpdate(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"v1.4", "1.3", true}, {"v1.10", "1.9", true}, {"v1.3", "1.3", false}, {"v1.2", "1.3", false}, {"v1.3.1", "1.3", true}, {"beta", "1.3", false}} {
		if newer(c.a, c.b) != c.want {
			t.Errorf("newer(%s,%s)", c.a, c.b)
		}
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	f, _ := z.Create("UnaxForge.exe")
	f.Write([]byte("MZfake"))
	z.Close()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/u/r/releases/latest" {
			fmt.Fprintf(w, `{"tag_name":"v9.0","assets":[{"name":"UnaxForge.zip","browser_download_url":"%s/u/r/releases/download/v9.0/UnaxForge.zip"}]}`, srv.URL)
			return
		}
		w.Write(buf.Bytes())
	}))
	defer srv.Close()
	apiBase, assetBase, updateRepo = srv.URL, srv.URL+"/", "u/r"
	defer func() { updateRepo = "" }()
	r := latestRelease()
	if r == nil || r.Version != "9.0" {
		t.Fatalf("release: %+v", r)
	}
	p, err := download(r)
	if b, _ := os.ReadFile(p); err != nil || string(b) != "MZfake" {
		t.Fatalf("download: %v", err)
	}
	r.digest = "sha256:00"
	if _, err := download(r); err == nil {
		t.Fatal("accepted a damaged file")
	}
}

