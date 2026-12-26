package web

import (
	"net/http"
	"regexp"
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
	if len(matches) != 3 {
		t.Fatalf("the page links %d static files, want 3 (icon, stylesheet, script)", len(matches))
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
