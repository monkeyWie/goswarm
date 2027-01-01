package webui

import (
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestEmbeddedFileHTTPBehavior(t *testing.T) {
	h := fileHandler(fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte("<title>Goswarm</title>")},
		"app.wasm":   &fstest.MapFile{Data: []byte("\x00asmfixture")},
	})
	r := httptest.NewRequest("GET", "http://goswarm/", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || w.Body.String() != "<title>Goswarm</title>" || w.Header().Get("Cache-Control") != "no-cache" {
		t.Fatal(w.Code, w.Body.String(), w.Header())
	}
	r = httptest.NewRequest("GET", "http://goswarm/app.wasm", nil)
	r.Header.Set("Range", "bytes=0-3")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 206 || w.Body.String() != "\x00asm" || w.Header().Get("Content-Type") != "application/wasm" {
		t.Fatal(w.Code, w.Body.String(), w.Header())
	}
	r = httptest.NewRequest("GET", "http://goswarm/data/devices.json", nil)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 404 {
		t.Fatal("served data outside embedded asset set", w.Code)
	}
}

func TestResumeStartupAsset(t *testing.T) {
	const name = "boot-1.0123456789.wasm.gzip"
	h := consoleHandler(fstest.MapFS{
		name:         &fstest.MapFile{Data: []byte("abcdefgh")},
		"index.html": &fstest.MapFile{Data: []byte("workspace")},
	})
	for _, test := range []struct {
		file, byteRange string
		status          int
	}{
		{name, "bytes=4-", 206},
		{name, "bytes=8-", 416},
		{name, "bytes=0-1,2-", 416},
		{name, "", 416},
		{"index.html", "bytes=1-", 404},
		{"dir/" + name, "bytes=1-", 404},
	} {
		req := httptest.NewRequest("GET", "/assets/chat/resume/"+test.file, nil)
		req.Header.Set("Range", test.byteRange)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != test.status {
			t.Errorf("%s %q: got %d, want %d", test.file, test.byteRange, w.Code, test.status)
		}
		if w.Code == 206 && (w.Body.String() != "efgh" || w.Header().Get("Content-Range") != "bytes 4-7/8" ||
			w.Header().Get("Content-Type") != "application/gzip" || w.Header().Get("Cache-Control") != "no-store") {
			t.Errorf("unexpected resume response: %v %q", w.Header(), w.Body)
		}
	}
}
