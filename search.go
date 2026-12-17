package main

import (
	_ "embed"
	"fmt"
	"html"
	"html/template"
	"path"
	"regexp"
	"slices"
	"strings"
)

// There is no server to search with, so every answer is made at build time:
//   - each word, eg: solaris or lemu, gets a plain page with the cards it finds,
//     for browsers without JavaScript
//   - search.html lists those words, and has a script with all the cards that
//     answers the search box
// Both find the same: the cards with every word of the query in the title or in
// the link names, see norm and has.

//go:embed search.js
var searchJS string

// word is a search word and the page with the cards it finds
type word struct {
	Name, Page string
	Tiles      []tile
}

type wordGroup struct {
	Name  string
	Words []word
}

// notWord is what makes no useful search page: versions and nothing at all
var notWord = regexp.MustCompile(`^\d{0,2}$|\.`)

// norm makes HP-UX, hpux and HP/UX the same, search.js does it to the query
func norm(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == ' ':
			return r
		}
		return -1
	}, strings.ToLower(s))
}

// has looks for a word in a searchText: anywhere, so os finds SunOS, but a
// number only at the start of a word, so 4 finds AIX 4.1.5 and not IA64
func has(text, word string) bool {
	if word[0] < 'a' {
		word = " " + word
	}
	return strings.Contains(text, word)
}

// searchText is what a search looks at, each word has a space before it
func searchText(t tile) string {
	s := " " + t.Title
	for _, l := range t.Links {
		s += " " + l.Name
	}
	return norm(s)
}

// searchWords picks the words that get a page: every word of the titles, and
// the first word of the link names, the rest of those is like "Net HiRes"
func searchWords(tiles []tile) []wordGroup {
	used := map[string]bool{"index": true, "search": true, "404": true}
	seen := map[string]bool{}
	systems, links := wordGroup{Name: "Systems"}, wordGroup{Name: "Emulators and links"}
	add := func(g *wordGroup, name string) {
		k := norm(name)
		if seen[k] || notWord.MatchString(k) {
			return
		}
		seen[k] = true
		w := word{Name: name, Page: slug(name, used) + ".html"}
		for _, t := range tiles {
			if has(searchText(t), k) {
				w.Tiles = append(w.Tiles, t)
			}
		}
		g.Words = append(g.Words, w)
	}
	for _, t := range tiles {
		for _, s := range strings.Fields(t.Title) {
			add(&systems, s)
		}
	}
	for _, t := range tiles {
		for _, l := range t.Links {
			s, _, _ := strings.Cut(strings.ReplaceAll(l.Name, "/", " "), " ") // Bochs/Qemu
			add(&links, s)
		}
	}
	for _, g := range []wordGroup{systems, links} {
		slices.SortFunc(g.Words, func(a, b word) int { return natCmp(a.Name, b.Name) })
	}
	return []wordGroup{systems, links}
}

// searchScript is search.js and the cards as calls to it, in a comment so
// browsers that do not know script show nothing
func searchScript(tiles []tile, cols int) template.HTML {
	var b strings.Builder
	fmt.Fprintf(&b, "<script type=\"text/javascript\" language=\"JavaScript\"><!--\n")
	fmt.Fprintf(&b, "var cols = %v, width = %v;\n%v", cols, 100/cols, searchJS)
	for _, t := range tiles {
		fmt.Fprintf(&b, "c(%v,%v,%v,%v,%v,%v);\n", quote(searchText(t)), quote(t.Title),
			quote(strings.TrimSuffix(t.Thumb, "_t.jpg")), quote(path.Ext(t.Full)), t.W, t.H)
		for _, l := range t.Links {
			fmt.Fprintf(&b, "l(%v,%v);\n", quote(l.Name), quote(strings.ReplaceAll(string(l.URL), " ", "%20")))
		}
	}
	b.WriteString("done();\n//--></script>")
	return template.HTML(b.String())
}

// quote makes a js string of html text, with nothing in it that needs a js
// escape or that ends the comment around the script
func quote(s string) string {
	return `"` + strings.NewReplacer(`\`, "&#92;", "--", "-&#45;").Replace(html.EscapeString(s)) + `"`
}
