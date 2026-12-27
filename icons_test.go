package main

import (
	"bytes"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var testPNG = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")

func writeTestPNG(t *testing.T, path string, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return data
}

func TestIconStoreServesRegisteredIcon(t *testing.T) {
	path := filepath.Join(t.TempDir(), "logo.png")
	if err := os.WriteFile(path, testPNG, 0600); err != nil {
		t.Fatal(err)
	}

	store := newIconStore()
	url, err := store.register(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(url, iconRoutePrefix) {
		t.Fatalf("icon URL %q does not start with %q", url, iconRoutePrefix)
	}

	nextCalled := false
	handler := store.middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		nextCalled = true
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
	if nextCalled {
		t.Fatal("middleware forwarded icon request to next handler")
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); got != "image/png" {
		t.Errorf("Content-Type = %q, want image/png", got)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
	}
	if !bytes.Equal(rec.Body.Bytes(), testPNG) {
		t.Errorf("body = %q, want %q", rec.Body.Bytes(), testPNG)
	}
}

func TestIconStoreServesThumbnail(t *testing.T) {
	path := filepath.Join(t.TempDir(), "large.png")
	original := writeTestPNG(t, path, 256, 128)

	store := newIconStore()
	url, err := store.register(path)
	if err != nil {
		t.Fatal(err)
	}
	handler := store.middleware(http.HandlerFunc(http.NotFound))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url+"?size=thumb", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); got != "image/png" {
		t.Errorf("Content-Type = %q, want image/png", got)
	}
	thumb, err := png.Decode(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if bounds := thumb.Bounds(); bounds.Dx() != 128 || bounds.Dy() != 64 {
		t.Fatalf("thumbnail size = %dx%d, want 128x64", bounds.Dx(), bounds.Dy())
	}

	recCached := httptest.NewRecorder()
	handler.ServeHTTP(recCached, httptest.NewRequest(http.MethodGet, url+"?size=thumb", nil))
	if !bytes.Equal(rec.Body.Bytes(), recCached.Body.Bytes()) {
		t.Error("cached thumbnail differs from the first response")
	}

	recFull := httptest.NewRecorder()
	handler.ServeHTTP(recFull, httptest.NewRequest(http.MethodGet, url, nil))
	if !bytes.Equal(recFull.Body.Bytes(), original) {
		t.Error("full-resolution response does not match the source file")
	}
}

func TestIconStoreThumbnailLeavesSmallImageUnchanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "small.png")
	original := writeTestPNG(t, path, 64, 32)

	store := newIconStore()
	url, err := store.register(path)
	if err != nil {
		t.Fatal(err)
	}
	handler := store.middleware(http.HandlerFunc(http.NotFound))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url+"?size=thumb", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !bytes.Equal(rec.Body.Bytes(), original) {
		t.Error("thumbnail of a small image should match the source file")
	}
}

func TestIconStoreThumbnailFallsBackForSVG(t *testing.T) {
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32"></svg>`)
	path := filepath.Join(t.TempDir(), "logo.svg")
	if err := os.WriteFile(path, svg, 0600); err != nil {
		t.Fatal(err)
	}

	store := newIconStore()
	url, err := store.register(path)
	if err != nil {
		t.Fatal(err)
	}
	handler := store.middleware(http.HandlerFunc(http.NotFound))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url+"?size=thumb", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); got != "image/svg+xml" {
		t.Errorf("Content-Type = %q, want image/svg+xml", got)
	}
	if !bytes.Equal(rec.Body.Bytes(), svg) {
		t.Error("SVG fallback should match the source file")
	}
}

func TestIconStoreMiddlewareRouting(t *testing.T) {
	store := newIconStore()
	handler := store.middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/index.js", nil))
	if rec.Code != http.StatusTeapot {
		t.Fatalf("non-icon request status = %d, want %d", rec.Code, http.StatusTeapot)
	}

	for _, target := range []string{
		iconRoutePrefix + "missing",
		iconRoutePrefix + "../secret",
		"/bot-icons/../../secret",
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %q status = %d, want %d", target, rec.Code, http.StatusNotFound)
		}
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, iconRoutePrefix+"id", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

func TestIconStoreRegisterRequiresRegularFile(t *testing.T) {
	store := newIconStore()
	if _, err := store.register(filepath.Join(t.TempDir(), "missing.png")); err == nil {
		t.Fatal("expected an error for a missing file")
	}
	if _, err := store.register(t.TempDir()); err == nil {
		t.Fatal("expected an error for a directory")
	}
}

func TestGetBotsAndScriptsReturnIconURLs(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "custom.png"), testPNG, 0600); err != nil {
		t.Fatal(err)
	}
	botConfig := "[settings]\nname = 'icon bot'\nlogo_file = 'custom.png'\n"
	if err := os.WriteFile(filepath.Join(directory, "icon.bot.toml"), []byte(botConfig), 0600); err != nil {
		t.Fatal(err)
	}
	scriptConfig := "[settings]\nname = 'icon script'\nlogo_file = 'custom.png'\n"
	if err := os.WriteFile(filepath.Join(directory, "icon.script.toml"), []byte(scriptConfig), 0600); err != nil {
		t.Fatal(err)
	}

	app := NewApp()
	bots := app.GetBots([]string{directory})
	if len(bots) != 1 {
		t.Fatalf("GetBots returned %d bots, want 1", len(bots))
	}
	if !strings.HasPrefix(bots[0].Icon, iconRoutePrefix) || strings.HasPrefix(bots[0].Icon, "data:") {
		t.Fatalf("bot icon = %q, want an icon URL", bots[0].Icon)
	}

	scripts := app.GetScripts([]string{directory})
	if len(scripts) != 1 {
		t.Fatalf("GetScripts returned %d scripts, want 1", len(scripts))
	}
	if !strings.HasPrefix(scripts[0].Icon, iconRoutePrefix) || strings.HasPrefix(scripts[0].Icon, "data:") {
		t.Fatalf("script icon = %q, want an icon URL", scripts[0].Icon)
	}
	if scripts[0].Config.Settings.LogoFile != "custom.png" {
		t.Fatalf("script logoFile = %q, want original config value", scripts[0].Config.Settings.LogoFile)
	}

	handler := app.icons.middleware(http.HandlerFunc(http.NotFound))
	for _, url := range []string{bots[0].Icon, scripts[0].Icon} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want %d", url, rec.Code, http.StatusOK)
		}
		if got := rec.Header().Get("Content-Type"); got != "image/png" {
			t.Errorf("GET %s Content-Type = %q, want image/png", url, got)
		}
		if !bytes.Equal(rec.Body.Bytes(), testPNG) {
			t.Errorf("GET %s body does not match the logo file", url)
		}
	}
}
