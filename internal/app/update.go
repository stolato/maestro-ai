package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const latestReleaseURL = "https://api.github.com/repos/stolato/maestro-ai/releases/latest"

type release struct {
	Tag    string `json:"tag_name"`
	Assets []struct {
		Name   string `json:"name"`
		URL    string `json:"browser_download_url"`
		Digest string `json:"digest"`
	} `json:"assets"`
}

func (r release) version() string { return strings.TrimPrefix(r.Tag, "v") }

var httpClient = http.Client{Timeout: 10 * time.Minute}

func get(url string) (*http.Response, error) {
	res, err := httpClient.Get(url)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("%s: %s", url, res.Status)
	}
	return res, nil
}

func (a *App) checkUpdate(url string) error {
	res, err := get(url)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var r release
	if err := json.NewDecoder(res.Body).Decode(&r); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.latest = r
	return nil
}

var versionFormat = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)$`)

// newer compares versions like 1.2.3; anything else is never newer.
func newer(v, than string) bool {
	a, b := versionFormat.FindStringSubmatch(v), versionFormat.FindStringSubmatch(than)
	if a == nil || b == nil {
		return false
	}
	for i := 1; i <= 3; i++ {
		x, _ := strconv.Atoi(a[i])
		y, _ := strconv.Atoi(b[i])
		if x != y {
			return x > y
		}
	}
	return false
}

// NewVersion is the version that can be installed, empty if this one is the latest.
func (a *App) NewVersion() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if v := a.latest.version(); newer(v, a.version) {
		return v
	}
	return ""
}
