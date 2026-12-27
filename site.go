package main

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"html"
	"html/template"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"log"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/image/draw"
)

//go:embed index.tmpl
var indexTmpl string

var page = template.Must(template.New("index").Parse(indexTmpl))

// notFound is the page GitHub Pages shows for a missing file
//
//go:embed 404.html
var notFound []byte

// favicon is the site icon shown in browser tabs and bookmarks, a "UZ"
// monogram on a dark tile, orange U and terminal-green Z. Multi-size .ico
// (16, 32, 48) so even old browsers that only fetch /favicon.ico get it.
//
//go:embed favicon.ico
var favicon []byte

// bigThumb is the thumbnail size for modern browsers, their cards are about
// 220 css pixels wide so this stays sharp on hidpi screens
const bigThumb = 400

// tile is a card the way the page shows it
type tile struct {
	ID, Title        string // ID is the anchor of the card on a page
	Links            []link
	Full, Thumb, Big string // screenshot urls, empty if none
	W, H             int    // small thumbnail size
}

// frame is what every page of a section has around its cards
type frame struct {
	Site           string // name of the section, eg: UNIX ZOO
	Root           string // from the section's folder up to the top of the site, eg: ../
	Header, Footer template.HTML
}

// view is a page the way index.tmpl shows it
type view struct {
	frame
	Name, Query string // of a search page, empty on the main page
	Rows        [][]tile
	Width       int // of a card, in percent
	Script      template.HTML
	Words       []wordGroup
}

// build renders the pages and the screenshots of one section, a map of file
// names in the section's folder to their contents, it also returns the cards
// the way the pages show them
func build(cards []card, f frame, cols, size int) (map[string][]byte, []tile, error) {
	site := map[string][]byte{}
	used := map[string]bool{}
	var tiles []tile
	for _, c := range cards {
		t := tile{ID: slug(c.Title, used), Title: c.Title, Links: c.Links}
		if c.Shot != "" {
			if err := addShot(site, &t, c.Shot, t.ID, size); err != nil {
				log.Printf("ignoring %v: %v", c.Shot, err)
			}
		}
		tiles = append(tiles, t)
	}

	render := func(file string, v view) error {
		v.frame, v.Width = f, 100/cols
		var b bytes.Buffer
		err := page.Execute(&b, v)
		site[file] = ascii(b.Bytes())
		return err
	}
	groups := searchWords(tiles)
	err := errors.Join(
		render("index.html", view{Rows: rows(tiles, cols)}),
		render("search.html", view{Name: "Search", Script: searchScript(tiles, cols), Words: groups}))
	for _, g := range groups {
		for _, w := range g.Words {
			err = errors.Join(err, render(w.Page, view{Name: w.Name, Query: w.Name, Rows: rows(w.Tiles, cols)}))
		}
	}
	return site, tiles, err
}

// rows splits cards into table rows, the last one is filled up with empty
// tiles so old browsers do not stretch its cards
func rows(tiles []tile, cols int) [][]tile {
	var out [][]tile
	for r := range slices.Chunk(tiles, cols) {
		r = slices.Clone(r)
		for len(r) < cols {
			r = append(r, tile{})
		}
		out = append(out, r)
	}
	return out
}

// save writes the site to a folder
func save(dir string, site map[string][]byte) error {
	for n, b := range site {
		p := filepath.Join(dir, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(p, b, 0644); err != nil {
			return err
		}
	}
	return nil
}

// addShot puts a screenshot and its thumbnails on the site, a small one
// for old browsers and a big one for modern browsers
func addShot(site map[string][]byte, t *tile, file, name string, size int) error {
	full, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	src, _, err := image.Decode(bytes.NewReader(full))
	if err != nil {
		return err
	}
	thumb, w, h, err := thumbnail(src, size)
	if err != nil {
		return err
	}
	big, _, _, err := thumbnail(src, bigThumb)
	if err != nil {
		return err
	}
	t.Full = "img/" + name + strings.ToLower(filepath.Ext(file))
	t.Thumb = "img/" + name + "_t.jpg"
	t.Big = "img/" + name + "_m.jpg"
	t.W, t.H = w, h
	site[t.Full], site[t.Thumb], site[t.Big] = full, thumb, big
	return nil
}

// thumbnail scales an image down to fit a size x size box, never up,
// as jpeg because old browsers that can not show png can show jpeg
func thumbnail(src image.Image, size int) ([]byte, int, int, error) {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	if w > size || h > size {
		if w >= h {
			w, h = size, max(1, h*size/w)
		} else {
			w, h = max(1, w*size/h), size
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src) // white behind transparent pixels
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
	var o bytes.Buffer
	err := jpeg.Encode(&o, dst, &jpeg.Options{Quality: 85})
	return o.Bytes(), w, h, err
}

// slug makes a file name from a title, AT&T 3b1 / 7300 Unix becomes
// at-t-3b1-7300-unix, used keeps the names unique
func slug(t string, used map[string]bool) string {
	var b strings.Builder
	for _, r := range strings.ToLower(t) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	s := strings.TrimSuffix(b.String(), "-")
	if s == "" {
		s = "card"
	}
	n := s
	for i := 2; used[n]; i++ {
		n = fmt.Sprintf("%v-%v", s, i)
	}
	used[n] = true
	return n
}

// ascii turns everything outside ascii into references like &#8482;
// so the page does not depend on the browser knowing utf-8
func ascii(b []byte) []byte {
	var o bytes.Buffer
	for _, r := range string(b) {
		if r < utf8.RuneSelf {
			o.WriteByte(byte(r))
			continue
		}
		fmt.Fprintf(&o, "&#%d;", r)
	}
	return o.Bytes()
}

// pageLink finds the links and pictures on a page, script makes its own
var (
	pageLink = regexp.MustCompile(`(?:href|src)="([^"]*)"`)
	script   = regexp.MustCompile(`(?is)<script.*?</script>`)
)

// checkLinks fails a link from a page of the site to a file the site does not
// have, eg: a header.html link to a section that moved
func checkLinks(site map[string][]byte) error {
	var errs []error
	for n, b := range site {
		if path.Ext(n) != ".html" {
			continue
		}
		for _, m := range pageLink.FindAllSubmatch(script.ReplaceAll(b, nil), -1) {
			u, err := url.Parse(html.UnescapeString(string(m[1])))
			if err != nil || u.Scheme != "" || u.Host != "" || u.Path == "" {
				continue // not a file of the site
			}
			p := path.Join(path.Dir(n), u.Path)
			if strings.HasPrefix(u.Path, "/") {
				p = path.Clean(u.Path)
			}
			if strings.HasSuffix(u.Path, "/") {
				p = path.Join(p, "index.html")
			}
			p = strings.TrimPrefix(p, "/")
			if _, ok := site[p]; !ok {
				errs = append(errs, fmt.Errorf("%v links to %s, the site has no %v", n, m[1], p))
			}
		}
	}
	slices.SortFunc(errs, func(a, b error) int { return strings.Compare(a.Error(), b.Error()) })
	return errors.Join(errs...)
}
