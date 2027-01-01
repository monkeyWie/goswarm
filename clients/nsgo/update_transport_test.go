//go:build !nsgo_noupdates && (windows || linux || (darwin && !ios))

package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

type releaseRequest func(*http.Request) (*http.Response, error)

func (r releaseRequest) RoundTrip(req *http.Request) (*http.Response, error) {
	return r(req)
}

func updateReply(status int, text string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(text)), Header: make(http.Header)}
}

func TestCheckGitHubBeforeMirrorEvenAfterOutage(t *testing.T) {
	const primary = githubReleases + "latest/download/" + updateManifest
	const backup = updateMirror + updateManifest
	const redirected = "https://release-assets.githubusercontent.com/test?private=transient"
	for _, fault := range []string{"blocked", "timeout", "error", "html"} {
		t.Run(fault, func(t *testing.T) {
			var calls []string
			var recovered bool
			client := http.Client{Transport: updateTransport{checkTimeout: 50 * time.Millisecond, base: releaseRequest(func(req *http.Request) (*http.Response, error) {
				calls = append(calls, req.URL.String())
				switch req.URL.String() {
				case primary:
					r := updateReply(302, "")
					r.Header.Set("Location", redirected)
					return r, nil
				case redirected:
					if recovered {
						return updateReply(200, "format: 1\noriginal"), nil
					}
					switch fault {
					case "blocked":
						return nil, errors.New("blocked")
					case "timeout":
						<-req.Context().Done()
						return nil, req.Context().Err()
					case "error":
						return updateReply(503, ""), nil
					default:
						return updateReply(200, "<html>login"), nil
					}
				case backup:
					if req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" {
						t.Fatal("sent credentials to mirror")
					}
					return updateReply(200, "format: 1\nbackup"), nil
				}
				t.Fatal("unexpected URL", req.URL)
				return nil, nil
			})}}
			for _, want := range []string{"backup", "original"} {
				req, _ := http.NewRequest("GET", primary, nil)
				req.Header.Set("Authorization", "private")
				resp, err := client.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				data, err := io.ReadAll(resp.Body)
				resp.Body.Close()
				if err != nil || string(data) != "format: 1\n"+want {
					t.Fatalf("got %q, %v", data, err)
				}
				recovered = true
			}
			if !slices.Equal(calls, []string{primary, redirected, backup, primary, redirected}) {
				t.Fatal(calls)
			}
		})
	}
}

func TestMirrorResumesOnlyTheVersionedRelease(t *testing.T) {
	const file = "v1.2.3/goswarm-1.2.3-linux-x64.AppImage"
	transport := updateTransport{base: releaseRequest(func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case githubReleases + "download/" + file:
			return updateReply(429, ""), nil
		case "https://dl.goswarm.ai/releases/" + file:
			if req.Header.Get("Range") != "bytes=4-" || req.Header.Get("If-Range") != "" {
				t.Fatal(req.Header)
			}
			return updateReply(206, "tail"), nil
		}
		t.Fatal(req.URL)
		return nil, nil
	})}
	req, _ := http.NewRequest("GET", githubReleases+"download/"+file, nil)
	req.Header.Set("Range", "bytes=4-")
	req.Header.Set("If-Range", "from-github")
	resp, err := transport.RoundTrip(req)
	if err != nil || resp.StatusCode != 206 {
		t.Fatalf("resume failed %v %v", resp, err)
	}
	resp.Body.Close()
}

func TestUpdateCancellationAndUnknownPathsNeverUseMirror(t *testing.T) {
	for _, raw := range []string{githubReleases + "latest/download/" + updateManifest, githubReleases + "download/v2.0.1/goswarm-app.exe?url=evil", "https://example.com/app"} {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		transport := updateTransport{base: releaseRequest(func(req *http.Request) (*http.Response, error) {
			if req.URL.String() != raw {
				t.Fatal("unexpected request", req.URL)
			}
			if !strings.Contains(raw, updateManifest) {
				return nil, errors.New("offline")
			}
			cancel()
			return nil, req.Context().Err()
		})}
		req, _ := http.NewRequestWithContext(ctx, "GET", raw, nil)
		if _, err := transport.RoundTrip(req); err == nil {
			t.Fatal("expected failure")
		}
	}
}
