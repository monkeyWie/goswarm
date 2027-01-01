//go:build !nsgo_noupdates && (windows || linux || (darwin && !ios))

package main

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const (
	githubReleases = "https://github.com/monkeyWie/goswarm/releases/"
	updateMirror   = "https://goswarm.ai/api/updates/"
	downloadMirror = "https://dl.goswarm.ai/releases/"
	updateManifest = "nsgo-update.yaml"
)

var releaseFile = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(?:-[a-zA-Z0-9.-]+)?/goswarm-[a-zA-Z0-9.-]+$`)

// NSGo normally tries mirrors first and remembers the last successful one.
// Here every new check starts at GitHub, including after a previous outage.
// Only the original published path is mapped to the CDN. Never forward a
// temporary GitHub redirect URL, credentials, or query string to the mirror.
type updateTransport struct {
	base         http.RoundTripper
	checkTimeout time.Duration
}

func (t updateTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	path, ok := strings.CutPrefix(req.URL.String(), githubReleases)
	if !ok || req.Method != http.MethodGet {
		return t.base.RoundTrip(req)
	}
	manifest := path == "latest/download/"+updateManifest
	file, download := strings.CutPrefix(path, "download/")
	if manifest {
		file = updateManifest
	} else if !download || !releaseFile.MatchString(file) {
		return t.base.RoundTrip(req)
	}

	// Follow GitHub's redirects within this attempt, so a blocked asset
	// host still falls back to the original file on the site.
	client := http.Client{Transport: t.base, CheckRedirect: releaseRedirect}
	if manifest {
		client.Timeout = t.checkTimeout
	}
	resp, err := client.Do(req.Clone(req.Context()))
	if err == nil {
		if manifest && resp.StatusCode == http.StatusOK {
			// Keep the first attempt bounded through the last byte. NSGo
			// verifies the returned bytes and rejects bad signatures.
			data, readErr := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
			resp.Body.Close()
			if readErr == nil && len(data) <= 1<<20 && bytes.HasPrefix(data, []byte("format: ")) {
				resp.Body = io.NopCloser(bytes.NewReader(data))
				return resp, nil
			}
		} else if !manifest && (resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusPartialContent) {
			return resp, nil
		} else {
			resp.Body.Close()
		}
	}
	if err := req.Context().Err(); err != nil {
		return nil, err
	}
	mirror := downloadMirror
	if manifest {
		mirror = updateMirror
	}
	backup, err := http.NewRequestWithContext(req.Context(), http.MethodGet, mirror+file, nil)
	if err != nil {
		return nil, err
	}
	if value := req.Header.Get("Range"); value != "" {
		// Validators belong to GitHub. NSGo verifies the full resumed digest.
		backup.Header.Set("Range", value)
	}
	return t.base.RoundTrip(backup)
}

func releaseRedirect(req *http.Request, via []*http.Request) error {
	u := req.URL
	if len(via) > 5 || u.Scheme != "https" || u.User != nil ||
		(u.Host != "github.com" && !strings.HasSuffix(u.Host, ".githubusercontent.com")) {
		return errors.New("unexpected release redirect")
	}
	return nil
}
