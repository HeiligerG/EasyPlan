package web

import (
	"bytes"
	"encoding/json"
	"image/png"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// assetPattern matches the addresses of the static files of a page.
var assetPattern = regexp.MustCompile(`(?:href|src)="(/static/[^"]+)"`)

// TestThePages_link_the_static_files_with_a_mark_of_their_content checks that
// an update of the application cannot run with a cached old stylesheet.
//
// The static files are cached for an hour. Without the mark a browser shows
// the new page with the old stylesheet until the cache has run out.
func TestThePages_link_the_static_files_with_a_mark_of_their_content(t *testing.T) {
	app := newTestApp(t, conceptToday)

	matches := assetPattern.FindAllStringSubmatch(app.get(t, "/").Body.String(), -1)
	if len(matches) != 5 {
		t.Fatalf("the page links %d static files, want 5 (manifest, two icons, stylesheet, script)", len(matches))
	}
	for _, match := range matches {
		address := match[1]
		path, mark, found := strings.Cut(address, "?v=")
		if !found {
			t.Errorf("the address %q has no mark", address)
			continue
		}
		rec := app.get(t, address)
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s answers with %d, want %d", address, rec.Code, http.StatusOK)
		}
		if etag := rec.Header().Get("ETag"); !strings.HasPrefix(etag, `"`+mark) {
			t.Errorf("the mark of %s is %q, it does not belong to the content %s", path, mark, etag)
		}
	}
}

// TestAssetURL_rejects_an_unknown_file checks that a typing error in a
// template is an error and not a broken link.
func TestAssetURL_rejects_an_unknown_file(t *testing.T) {
	if address, err := assetURL("missing.css"); err == nil {
		t.Errorf("assetURL() returns %q, want an error", address)
	}
}

// TestTheIcon_is_an_SVG checks the type of the icon. The header nosniff makes
// the browser drop the icon when the type is wrong.
func TestTheIcon_is_an_SVG(t *testing.T) {
	app := newTestApp(t, conceptToday)
	if got := app.get(t, "/static/favicon.svg").Header().Get("Content-Type"); got != "image/svg+xml" {
		t.Errorf("the type of the icon is %q, want %q", got, "image/svg+xml")
	}
}

// TestTheManifest_names_icons_and_pages_that_exist checks what a phone needs
// to install the application.
func TestTheManifest_names_icons_and_pages_that_exist(t *testing.T) {
	app := newAuthApp(t)

	// The browser fetches the manifest and the icons without the cookie.
	rec := app.get(t, "/static/manifest.json")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("the manifest answers with %d and %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	var manifest struct {
		StartURL  string `json:"start_url"`
		Display   string `json:"display"`
		Icons     []struct{ Src, Sizes, Purpose string }
		Shortcuts []struct{ URL string }
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &manifest); err != nil {
		t.Fatalf("the manifest is no JSON: %v", err)
	}
	if manifest.Display != "standalone" || len(manifest.Icons) != 3 || len(manifest.Shortcuts) == 0 {
		t.Errorf("the manifest is incomplete: %+v", manifest)
	}
	for _, icon := range manifest.Icons {
		config, err := png.DecodeConfig(bytes.NewReader(app.get(t, icon.Src).Body.Bytes()))
		if err != nil {
			t.Errorf("%s is no PNG: %v", icon.Src, err)
			continue
		}
		if size := strconv.Itoa(config.Width) + "x" + strconv.Itoa(config.Height); size != icon.Sizes {
			t.Errorf("%s has the size %s, the manifest names %s", icon.Src, size, icon.Sizes)
		}
	}
	cookie := app.login(t)
	pages := []string{manifest.StartURL}
	for _, shortcut := range manifest.Shortcuts {
		pages = append(pages, shortcut.URL)
	}
	for _, page := range pages {
		if rec := app.request(t, http.MethodGet, page, cookie, nil); rec.Code != http.StatusOK {
			t.Errorf("the manifest leads to %s, it answers with %d", page, rec.Code)
		}
	}
}
