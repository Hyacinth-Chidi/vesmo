// Package logos finds an app logo for a 5SIM service: the bundled Simple
// Icons set (CC0-1.0, see LICENSE-simple-icons.md; the logos themselves are
// trademarks of their owners, see DISCLAIMER-simple-icons.md) drawn as a
// ready-made tile, and checks logos the owner uploads.
//
// Regenerate simpleicons.json.gz with ./gen when updating Simple Icons.
package logos

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

//go:embed simpleicons.json.gz
var bundle []byte

// Icon is one Simple Icons entry: a 24x24 single-path logo and its brand colour.
type Icon struct {
	Slug    string   `json:"s"`
	Title   string   `json:"t"`
	Hex     string   `json:"h"`
	Aliases []string `json:"a,omitempty"`
	Path    string   `json:"p"`
}

// aliases maps 5SIM spellings to Simple Icons slugs where the names differ.
var aliases = map[string]string{
	"tencentqq": "qq",
	"weibo":     "sinaweibo",
	"grabtaxi":  "grab",
}

var (
	once  sync.Once
	index map[string]*Icon
)

func load() {
	zr, err := gzip.NewReader(bytes.NewReader(bundle))
	if err != nil {
		return
	}
	var icons []*Icon
	if err := json.NewDecoder(zr).Decode(&icons); err != nil {
		return
	}
	idx := make(map[string]*Icon, len(icons)*2)
	add := func(k string, ic *Icon) {
		if k != "" && idx[k] == nil {
			idx[k] = ic
		}
	}
	// Slugs win over titles, titles over aliases.
	for _, ic := range icons {
		add(ic.Slug, ic)
	}
	for _, ic := range icons {
		add(norm(ic.Title), ic)
	}
	for _, ic := range icons {
		for _, a := range ic.Aliases {
			add(norm(a), ic)
		}
	}
	index = idx
}

func norm(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

var paren = regexp.MustCompile(`\(([^)]*)\)`)

// Match returns the bundled logo for a 5SIM service, or nil when there is none.
func Match(slug, name string) *Icon {
	once.Do(load)
	if index == nil {
		return nil
	}
	cands := []string{}
	if a, ok := aliases[norm(slug)]; ok {
		cands = append(cands, a)
	}
	cands = append(cands, norm(slug), norm(name), norm(paren.ReplaceAllString(name, "")))
	for _, m := range paren.FindAllStringSubmatch(name, -1) {
		cands = append(cands, norm(m[1]))
	}
	for _, c := range cands {
		if ic := index[c]; c != "" && ic != nil {
			return ic
		}
	}
	return nil
}

// Tile draws the icon as a square 48x48 SVG: the logo in its brand colour on
// a dark tint of that colour. Near-black brands are drawn light so they show
// on the app's black background. The app rounds the corners.
func Tile(ic *Icon) []byte {
	r, g, b := rgb(ic.Hex)
	fg := "#" + strings.ToUpper(ic.Hex)
	tr, tg, tb := r*18/100, g*18/100, b*18/100
	if (2126*r+7152*g+722*b)/10000 < 40 { // too dark to read on black (luminance below ~0.16)
		fg, tr, tg, tb = "#F5F5F5", 0x24, 0x24, 0x24
	}
	return fmt.Appendf(nil, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 48 48">`+
		`<rect width="48" height="48" fill="#%02X%02X%02X"/>`+
		`<path transform="translate(13 13) scale(0.9167)" fill="%s" d="%s"/></svg>`,
		tr, tg, tb, fg, ic.Path)
}

func rgb(hex string) (int, int, int) {
	v, err := strconv.ParseUint(strings.TrimPrefix(hex, "#"), 16, 32)
	if err != nil || len(strings.TrimPrefix(hex, "#")) != 6 {
		return 0x80, 0x80, 0x80
	}
	return int(v >> 16 & 0xFF), int(v >> 8 & 0xFF), int(v & 0xFF)
}

// MaxUpload is the largest logo the owner may upload.
const MaxUpload = 256 << 10

// Upload types the app and admin panel can show.
var uploadTypes = map[string]bool{"image/png": true, "image/webp": true, "image/svg+xml": true}

// CheckUpload validates an uploaded logo: an allowed type, at most MaxUpload
// bytes, content that really is that type, and for SVG no scripts or event
// handlers.
func CheckUpload(contentType string, data []byte) error {
	if !uploadTypes[contentType] {
		return errors.New("Upload a PNG, WebP or SVG image.")
	}
	if len(data) == 0 {
		return errors.New("The file is empty.")
	}
	if len(data) > MaxUpload {
		return errors.New("The logo must be 256 KB or smaller.")
	}
	switch contentType {
	case "image/png":
		if !bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
			return errors.New("That file isn't a PNG image.")
		}
	case "image/webp":
		if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
			return errors.New("That file isn't a WebP image.")
		}
	case "image/svg+xml":
		return checkSVG(data)
	}
	return nil
}

func checkSVG(data []byte) error {
	notSVG := errors.New("That file isn't an SVG image.")
	unsafe := errors.New("SVG logos can't contain scripts, links to other files or event handlers.")
	dec := xml.NewDecoder(bytes.NewReader(data))
	first := true
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			if first {
				return notSVG
			}
			return nil
		}
		if err != nil {
			return notSVG
		}
		switch t := tok.(type) {
		case xml.Directive:
			if bytes.Contains(bytes.ToUpper(t), []byte("ENTITY")) {
				return unsafe
			}
		case xml.StartElement:
			name := strings.ToLower(t.Name.Local)
			if first && name != "svg" {
				return notSVG
			}
			first = false
			if name == "script" || name == "foreignobject" || name == "iframe" {
				return unsafe
			}
			for _, a := range t.Attr {
				an := strings.ToLower(a.Name.Local)
				if strings.HasPrefix(an, "on") {
					return unsafe
				}
				if an == "href" && !strings.HasPrefix(strings.TrimSpace(a.Value), "#") &&
					!strings.HasPrefix(strings.TrimSpace(a.Value), "data:image/") {
					return unsafe
				}
			}
		}
	}
}
