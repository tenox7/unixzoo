package main

import (
	"path"
	"path/filepath"
	"strings"
	"testing"
)

// setDirs points the content folders at test folders for one test
func setDirs(t *testing.T, unix, vms string) {
	t.Helper()
	oc, ov := *contentDir, *vmsDir
	*contentDir, *vmsDir = unix, vms
	t.Cleanup(func() { *contentDir, *vmsDir = oc, ov })
}

// a content folder inside another would make its cards one card of the other,
// two sections in one folder of the site would mix their pages
func TestSections(t *testing.T) {
	all := sections()
	if all[0].Out != "" {
		t.Errorf("the first section is the main page, it must be at the top of the site, not %q", all[0].Out)
	}
	inside := func(a, b string) bool {
		r, err := filepath.Rel(a, b)
		return err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator))
	}
	for i, a := range all {
		if a.Out != "" && (path.Clean(a.Out)+"/" != a.Out || path.IsAbs(a.Out) || strings.HasPrefix(a.Out, "..")) {
			t.Errorf("%v: folder %q must be a plain folder name ending in /", a.Name, a.Out)
		}
		if a.Name == "" || a.Dir == "" {
			t.Errorf("section %+v needs a name and a content folder", a)
		}
		for _, b := range all[i+1:] {
			if a.Out == b.Out || a.Name == b.Name {
				t.Errorf("%v and %v have the same name or site folder", a.Name, b.Name)
			}
			if inside(a.Dir, b.Dir) || inside(b.Dir, a.Dir) {
				t.Errorf("content folders %v and %v must not be one inside the other", a.Dir, b.Dir)
			}
		}
	}
}

func TestGenerate(t *testing.T) {
	unix, vms := t.TempDir(), t.TempDir()
	setDirs(t, unix, vms)
	url := []byte("[InternetShortcut]\r\nURL=http://example.com/\r\n")
	mkFile(t, filepath.Join(unix, "DEC Ultrix 4.5 VAX", "SIMH.url"), url)
	mkPng(t, filepath.Join(unix, "DEC Ultrix 4.5 VAX", "screenshot.png"), 64, 48)
	mkFile(t, filepath.Join(unix, "header.html"), []byte(`<p>unix top<br>Also featuring <a href="vms/index.html">VMS / OpenVMS Corner</a> !`))
	mkFile(t, filepath.Join(vms, "DEC VAX∕VMS 5.5-2", "SIMH.url"), url)
	mkPng(t, filepath.Join(vms, "DEC VAX∕VMS 5.5-2", "screenshot.png"), 64, 48)
	mkFile(t, filepath.Join(vms, "header.html"), []byte(`<p>vms top<br>Back to <a href="../index.html">UNIX ZOO</a>`))

	site, err := generate()
	if err != nil {
		t.Fatal(err)
	}
	// both sections have the words VAX and SIMH, each gets its own page
	for _, f := range []string{"404.html", "favicon.ico", "index.html", "search.html", "vax.html", "simh.html", "img/dec-ultrix-4-5-vax.png", "img/dec-ultrix-4-5-vax_t.jpg",
		"vms/index.html", "vms/search.html", "vms/vax-vms.html", "vms/simh.html", "vms/img/dec-vax-vms-5-5-2.png", "vms/img/dec-vax-vms-5-5-2_t.jpg"} {
		if site[f] == nil {
			t.Errorf("%v is missing", f)
		}
	}
	for _, f := range []string{"vms/404.html", "vms/favicon.ico", "img/dec-vax-vms-5-5-2.png", "vms/img/dec-ultrix-4-5-vax.png"} {
		if site[f] != nil {
			t.Errorf("%v must not be made", f)
		}
	}
	// no page of a section has a card, a picture or the header of the other
	unixOnly := []string{"DEC Ultrix 4.5 VAX", "dec-ultrix", "unix top"}
	vmsOnly := []string{"DEC VAX/VMS 5.5-2", "dec-vax-vms", "vms top"}
	for n, b := range site {
		if path.Ext(n) != ".html" || n == "404.html" {
			continue
		}
		own, other := unixOnly, vmsOnly
		if strings.HasPrefix(n, "vms/") {
			own, other = vmsOnly, unixOnly
		}
		for _, s := range other {
			if strings.Contains(string(b), s) {
				t.Errorf("%v has %q of the other section", n, s)
			}
		}
		if !strings.Contains(string(b), own[0]) {
			t.Errorf("%v is missing its card %q", n, own[0])
		}
	}
	for f, want := range map[string][]string{
		"index.html":     {"<title>UNIX ZOO</title>", "<h1>UNIX ZOO</h1>", `href="favicon.ico"`, `Also featuring <a href="vms/index.html">VMS / OpenVMS Corner</a> !`},
		"vax.html":       {`<a href="index.html">UNIX ZOO</a>: VAX</h1>`, `href="vms/index.html"`},
		"vms/index.html": {"<title>VMS / OpenVMS Corner</title>", "<h1>VMS / OpenVMS Corner</h1>", `href="../favicon.ico"`, `Back to <a href="../index.html">UNIX ZOO</a>`, `src="img/dec-vax-vms-5-5-2_t.jpg"`},
		"vms/simh.html":  {`<a href="index.html">VMS / OpenVMS Corner</a>: SIMH</h1>`, `href="../index.html"`, `<form action="search.html"`},
	} {
		for _, s := range want {
			if !strings.Contains(string(site[f]), s) {
				t.Errorf("%v is missing %q", f, s)
			}
		}
	}
}

func TestGenerateFails(t *testing.T) {
	url := []byte("[InternetShortcut]\r\nURL=http://example.com/\r\n")
	cases := []struct {
		name, want string
		make       func(unix, vms string) (string, string)
	}{
		{"no vms folder", "missing", func(unix, vms string) (string, string) {
			return unix, filepath.Join(vms, "missing")
		}},
		{"no vms cards", "no cards", func(unix, vms string) (string, string) {
			mkFile(t, filepath.Join(vms, "header.html"), []byte("<p>hi"))
			return unix, vms
		}},
		{"unix page in the way of vms/", "vms.html", func(unix, vms string) (string, string) {
			mkFile(t, filepath.Join(unix, "DEC Eunice on VMS", "Wiki.url"), url)
			mkFile(t, filepath.Join(vms, "DEC VAX∕VMS 5.5-2", "SIMH.url"), url)
			return unix, vms
		}},
		{"header link to no page", "vmz/index.html", func(unix, vms string) (string, string) {
			mkFile(t, filepath.Join(unix, "header.html"), []byte(`<a href="vmz/index.html">VMS</a>`))
			mkFile(t, filepath.Join(vms, "DEC VAX∕VMS 5.5-2", "SIMH.url"), url)
			return unix, vms
		}},
	}
	for _, c := range cases {
		unix, vms := t.TempDir(), t.TempDir()
		mkFile(t, filepath.Join(unix, "DEC Ultrix 4.5 VAX", "SIMH.url"), url)
		u, v := c.make(unix, vms)
		setDirs(t, u, v)
		if _, err := generate(); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: got %v, want an error with %q", c.name, err, c.want)
		}
	}
}

func TestCheckLinks(t *testing.T) {
	site := map[string][]byte{
		"index.html":        []byte(`<a href="vms/">x</a> <a href="search.html?q=a&amp;b=c">s</a> <a href="./">top</a>`),
		"search.html":       nil,
		"vms/index.html":    []byte(`<a href="../index.html">a</a> <a href="/">b</a> <a href="/vms/">c</a> <a href="https://example.com/x">d</a> <a href="#top">e</a> <a href="mailto:x@example.com">f</a> <img src="img/a_t.jpg">`),
		"vms/img/a_t.jpg":   []byte(`href="nope.html"`), // not a page, not looked at
		"vms/search.html":   []byte(`<a href="index.html">x</a>`),
		"img/unix_t.jpg":    nil,
		"vms/img/vms_t.jpg": nil,
	}
	site["search.html"] = []byte(`<img src="img/unix_t.jpg">`)
	if err := checkLinks(site); err != nil {
		t.Errorf("good links: %v", err)
	}
	site["vms/search.html"] = []byte(`<a href="../../index.html">a</a> <img src="img/unix_t.jpg"> <a href="search2.html">c</a>`)
	err := checkLinks(site)
	for _, want := range []string{"../../index.html", "vms/img/unix_t.jpg", "vms/search2.html"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("bad link %v: got %v", want, err)
		}
	}
}
