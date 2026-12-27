package main

import (
	"html/template"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestHas(t *testing.T) {
	text := searchText(tile{Title: "Apple A/UX 3.1", Links: []link{{Name: "Bochs/Qemu"}, {Name: "86Box Net HiRes"}}}) + searchText(tile{Title: "IBM AIX 5.1 IA64"})
	for _, s := range []string{"apple", "A/UX", "aux", "3.1", "3", "qemu", "86box", "AIX", "IA64"} {
		if !has(text, norm(s)) {
			t.Errorf("%q not found in %q", s, text)
		}
	}
	for _, s := range []string{"solaris", "4", "64", "1"} { // numbers only at the start of a word
		if has(text, norm(s)) {
			t.Errorf("%q found in %q", s, text)
		}
	}
}

func TestSearchWords(t *testing.T) {
	tiles := []tile{
		{Title: "Apple A/UX 3.1", Links: []link{{Name: "LEMU"}}},
		{Title: "NetBSD/atari 6.1.4 68k", Links: []link{{Name: "Hatari"}}},
		{Title: "SCO Index 5.0.6e"},
		{Title: "Sun Solaris 7 X86", Links: []link{{Name: "Blog Post"}, {Name: "LEMU"}}},
		{Title: "SUN Solaris 10", Links: []link{{Name: "Bochs/Qemu"}, {Name: "/"}}},
	}
	want := [][]string{
		{"68k=68k.html 1", "A/UX=a-ux.html 1", "Apple=apple.html 1", "Index=index-2.html 1", "NetBSD/atari=netbsd-atari.html 1", "SCO=sco.html 1", "Solaris=solaris.html 2", "Sun=sun.html 2", "X86=x86.html 1"},
		{"Blog=blog.html 1", "Bochs=bochs.html 1", "Hatari=hatari.html 1", "LEMU=lemu.html 2"},
	}
	for i, g := range searchWords(tiles) {
		var got []string
		for _, w := range g.Words {
			got = append(got, w.Name+"="+w.Page+" "+string(rune('0'+len(w.Tiles))))
		}
		if !slices.Equal(got, want[i]) {
			t.Errorf("%v: got %q, want %q", g.Name, got, want[i])
		}
	}
}

// browsers without JavaScript see the script as an html comment, some end it
// at the first > and some at the first --
func TestSearchScript(t *testing.T) {
	s := string(ascii([]byte(searchScript([]tile{
		{Title: `A "B" <c> --- \ Ü`, Links: []link{{"x--y", template.URL("http://example.com/a b--c?d=1&e=2")}}},
		{Title: "Dell Unix 2.2", Full: "img/dell.png", Thumb: "img/dell_t.jpg", Big: "img/dell_m.jpg", W: 160, H: 120},
	}, 5))))
	body, ok := strings.CutPrefix(s, "<script type=\"text/javascript\" language=\"JavaScript\"><!--\n")
	body, ok2 := strings.CutSuffix(body, "//--></script>")
	if !ok || !ok2 {
		t.Fatalf("script is not in a comment: %q", s)
	}
	for _, bad := range []string{">", "--", "</"} {
		if i := strings.Index(body, bad); i >= 0 {
			t.Errorf("%q in the script: %q", bad, body[max(0, i-40):min(len(body), i+40)])
		}
	}
	for _, w := range []string{
		"var cols = 5, width = 20;",
		`c(" a b c    xy","A &#34;B&#34; &lt;c&gt; -&#45;- &#92; &#220;","","",0,0);`,
		`l("x-&#45;y","http://example.com/a%20b-&#45;c?d=1&amp;e=2");`,
		`c(" dell unix 2.2","Dell Unix 2.2","img/dell",".png",160,120);`,
	} {
		if !strings.Contains(body, w) {
			t.Errorf("script is missing %q", w)
		}
	}
}

func TestSearchPages(t *testing.T) {
	shot := filepath.Join(t.TempDir(), "shot.png")
	mkPng(t, shot, 640, 480)
	site, _, err := build([]card{
		{Title: "Dell Unix 2.2", Shot: shot, Links: []link{{"86Box", "http://example.com/dell"}}},
		{Title: "Sun Solaris 7", Links: []link{{"LEMU", "http://example.com/sol7"}}},
	}, frame{Site: "UNIX ZOO"}, 5, 160)
	if err != nil {
		t.Fatal(err)
	}
	p := string(site["86box.html"])
	for _, s := range []string{"<title>UNIX ZOO: 86Box</title>", `<a href="index.html">UNIX ZOO</a>`, `value="86Box"`, "<b>Dell Unix 2.2</b>", `href="http://example.com/dell"`} {
		if !strings.Contains(p, s) {
			t.Errorf("86box.html is missing %q", s)
		}
	}
	if strings.Contains(p, "Solaris") || strings.Contains(p, "<script") {
		t.Error("86box.html must have only the cards it finds, and no script")
	}
	if n := strings.Count(p, `<td class="pad"`); n != 4 {
		t.Errorf("%v empty cells, want 4", n)
	}
	s := string(site["search.html"])
	for _, w := range []string{`<a href="solaris.html">Solaris</a> (1)`, `<a href="lemu.html">LEMU</a> (1)`, `c(" sun solaris 7 lemu",`} {
		if !strings.Contains(s, w) {
			t.Errorf("search.html is missing %q", w)
		}
	}
	if i := string(site["index.html"]); !strings.Contains(i, `<form action="search.html" method="get">`) || strings.Contains(i, "<script") {
		t.Error("index.html needs the search box and no script")
	}
}
