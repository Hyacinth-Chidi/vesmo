// Command gen packs the Simple Icons npm package (CC0-1.0) into
// simpleicons.json.gz for the logos package to embed.
//
//	npm pack simple-icons && tar -xzf simple-icons-*.tgz
//	go run ./internal/logos/gen -pkg package -out internal/logos/simpleicons.json.gz
package main

import (
	"compress/gzip"
	"encoding/json"
	"flag"
	"log"
	"os"
	"path/filepath"
	"regexp"
)

type meta struct {
	Title   string `json:"title"`
	Slug    string `json:"slug"`
	Hex     string `json:"hex"`
	Aliases *struct {
		Aka []string `json:"aka"`
	} `json:"aliases"`
}

type icon struct {
	Slug    string   `json:"s"`
	Title   string   `json:"t"`
	Hex     string   `json:"h"`
	Aliases []string `json:"a,omitempty"`
	Path    string   `json:"p"`
}

var pathRe = regexp.MustCompile(`<path d="([^"]+)"`)

func main() {
	pkg := flag.String("pkg", "package", "unpacked simple-icons npm package")
	out := flag.String("out", "simpleicons.json.gz", "output file")
	flag.Parse()
	raw, err := os.ReadFile(filepath.Join(*pkg, "data", "simple-icons.json"))
	if err != nil {
		log.Fatal(err)
	}
	var all []meta
	if err := json.Unmarshal(raw, &all); err != nil {
		log.Fatal(err)
	}
	icons := make([]icon, 0, len(all))
	for _, m := range all {
		svg, err := os.ReadFile(filepath.Join(*pkg, "icons", m.Slug+".svg"))
		if err != nil {
			log.Fatalf("%s: %v", m.Slug, err)
		}
		p := pathRe.FindSubmatch(svg)
		if p == nil {
			log.Fatalf("%s: no path", m.Slug)
		}
		ic := icon{Slug: m.Slug, Title: m.Title, Hex: m.Hex, Path: string(p[1])}
		if m.Aliases != nil {
			ic.Aliases = m.Aliases.Aka
		}
		icons = append(icons, ic)
	}
	f, err := os.Create(*out)
	if err != nil {
		log.Fatal(err)
	}
	zw, _ := gzip.NewWriterLevel(f, gzip.BestCompression)
	if err := json.NewEncoder(zw).Encode(icons); err != nil {
		log.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
	log.Printf("wrote %d icons to %s", len(icons), *out)
}
