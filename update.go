package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var (
	version    = "1.4.1"
	updateRepo = "u0091707336-sudo/unaxforge"
	apiBase    = "https://api.github.com"
	assetBase  = "https://github.com/"
)

const maxDownload = 60 << 20

type release struct {
	Version string `json:"version"`
	url     string
	digest  string
}

// newer reports whether version a (like "v1.10") is above b.
func newer(a, b string) bool {
	parts := func(v string) (out [3]int, ok bool) {
		s := strings.Split(strings.TrimPrefix(strings.ToLower(v), "v"), ".")
		if len(s) > 3 {
			return out, false
		}
		for i, p := range s {
			n, err := strconv.Atoi(p)
			if err != nil {
				return out, false
			}
			out[i] = n
		}
		return out, true
	}
	x, ok1 := parts(a)
	y, ok2 := parts(b)
	if !ok1 || !ok2 {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

func fetch(url string, limit int64, timeout time.Duration) ([]byte, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "UnaxForge/"+version)
	res, err := (&http.Client{Timeout: timeout}).Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, errors.New(res.Status)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err == nil && int64(len(b)) > limit {
		err = errors.New("too big")
	}
	return b, err
}

// latestRelease returns nil when there is nothing newer (or no connection).
func latestRelease() *release {
	if updateRepo == "" {
		return nil
	}
	b, err := fetch(apiBase+"/repos/"+updateRepo+"/releases/latest", 1<<20, 8*time.Second)
	if err != nil {
		return nil
	}
	var r struct {
		Tag    string `json:"tag_name"`
		Assets []struct {
			Name   string `json:"name"`
			URL    string `json:"browser_download_url"`
			Digest string `json:"digest"`
		} `json:"assets"`
	}
	if json.Unmarshal(b, &r) != nil || !newer(r.Tag, version) {
		return nil
	}
	for _, want := range []string{"UnaxForge.exe", "UnaxForge.zip"} {
		for _, a := range r.Assets {
			if a.Name == want && strings.HasPrefix(a.URL, assetBase+updateRepo+"/releases/download/") {
				return &release{strings.TrimPrefix(r.Tag, "v"), a.URL, a.Digest}
			}
		}
	}
	return nil
}

// download saves the new program to a temporary folder and returns its path.
func download(r *release) (string, error) {
	b, err := fetch(r.url, maxDownload, 5*time.Minute)
	if err != nil {
		return "", err
	}
	if want, ok := strings.CutPrefix(r.digest, "sha256:"); ok {
		if got := sha256.Sum256(b); hex.EncodeToString(got[:]) != want {
			return "", errors.New("damaged download")
		}
	}
	if strings.HasSuffix(r.url, ".zip") {
		z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			return "", err
		}
		f, err := z.Open("UnaxForge.exe")
		if err != nil {
			return "", err
		}
		defer f.Close()
		if b, err = io.ReadAll(io.LimitReader(f, maxDownload)); err != nil {
			return "", err
		}
	}
	if !bytes.HasPrefix(b, []byte("MZ")) {
		return "", errors.New("not a Windows program")
	}
	dir, err := os.MkdirTemp("", "unaxforge-update-")
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "UnaxForge.exe")
	return path, os.WriteFile(path, b, 0o755)
}

