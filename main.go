// UNIX ZOO static site generator

package main

import (
	"flag"
	"fmt"
	"log"
	"path/filepath"
	"strings"
)

var (
	contentDir = flag.String("content", "content", "Unix content folder, one subfolder per card")
	vmsDir     = flag.String("vms", "vms", "VMS corner content folder, one subfolder per card, built into vms/ of the site")
	outDir     = flag.String("out", "site", "folder to build the site into, empty to only check the content")
	strict     = flag.Bool("strict", false, "fail if anything in the content folder is left out of the site, for pull request checks")
	preview    = flag.Bool("preview", false, "show the site in the browser from a local web server, reload the page to see edits")
	listenAddr = flag.String("addr", "localhost:8080", "web server address for -preview, eg: :8080 to let other computers see it")
	numCols    = flag.Int("cols", 5, "cards per row in old browsers, modern browsers fit the window")
	thumbSize  = flag.Int("thumb", 160, "max thumbnail width and height in pixels for old browsers")
)

// section is one gallery of the site. Each is built from its own content
// folder into its own folder of the site, with its own pictures and search
// pages, so a card of one never shows up in another.
type section struct {
	Name string // at the top of its pages
	Dir  string // content folder: one subfolder per card, header.html, footer.html
	Out  string // folder of the site, empty for the top, else ending in /
}

// sections lists the galleries, the first is the main page of the site
func sections() []section {
	return []section{
		{Name: "UNIX ZOO", Dir: *contentDir},
		{Name: "VMS / OpenVMS Corner", Dir: *vmsDir, Out: "vms/"},
	}
}

// generate builds every section and puts them together into one site
func generate() (map[string][]byte, error) {
	all := sections()
	site := map[string][]byte{"404.html": notFound, "favicon.ico": favicon}
	var kits []newKit
	for _, s := range all {
		files, k, err := buildSection(s)
		if err != nil {
			return nil, err
		}
		kits = append(kits, k...)
		for n, b := range files {
			p := s.Out + n
			if _, ok := site[p]; ok {
				return nil, fmt.Errorf("%v: %v is made twice", s.Dir, p)
			}
			site[p] = b
		}
	}
	var err error
	if site["feed.xml"], err = feed(kits); err != nil {
		return nil, err
	}
	// GitHub Pages can answer /vms with vms.html, a search page of the top
	for _, s := range all {
		if d := strings.TrimSuffix(s.Out, "/"); d != "" && site[d+".html"] != nil {
			return nil, fmt.Errorf("a card or link makes %v.html, it would hide %v at %v", d, s.Name, s.Out)
		}
	}
	// eg: the links between the sections in header.html
	return site, checkLinks(site)
}

// buildSection reads the content folder of a section and builds its pages, it
// also returns the kits for the feed
func buildSection(s section) (map[string][]byte, []newKit, error) {
	cards, err := readContent(s.Dir)
	if err != nil {
		return nil, nil, err
	}
	// an unmounted share or a wrong path would otherwise wipe the live site
	if len(cards) == 0 {
		return nil, nil, fmt.Errorf("no cards in %v, refusing to build an empty site", s.Dir)
	}
	f := frame{Site: s.Name, Root: strings.Repeat("../", strings.Count(s.Out, "/"))}
	if f.Header, err = fragment(filepath.Join(s.Dir, "header.html")); err != nil {
		return nil, nil, err
	}
	if f.Footer, err = fragment(filepath.Join(s.Dir, "footer.html")); err != nil {
		return nil, nil, err
	}
	site, tiles, err := build(cards, f, *numCols, *thumbSize)
	if err != nil {
		return nil, nil, err
	}
	kits, err := newKits(s, tiles)
	return site, kits, err
}

func main() {
	flag.Parse()
	if *numCols < 1 || *thumbSize < 1 {
		log.Fatal("-cols and -thumb must be 1 or more")
	}
	if *preview {
		log.Fatal(serve(*listenAddr))
	}

	site, err := generate()
	if err != nil {
		log.Fatal(err)
	}
	if *strict && problems > 0 {
		log.Fatalf("-strict: fix the %v problem(s) above", problems)
	}
	if *outDir == "" {
		return
	}
	if err := save(*outDir, site); err != nil {
		log.Fatal(err)
	}
	log.Printf("saved %v", filepath.Join(*outDir, "index.html"))
}
