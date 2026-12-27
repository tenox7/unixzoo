package main

import (
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestIsKit(t *testing.T) {
	for n, want := range map[string]bool{"LEMU": true, "86Box Net HiRes": true, "▶️ Web": true, "Bochs/Qemu": true,
		"Wiki": false, "Blog Post": false, "LEMU Blog": false, "github": false, "9nut GH": false, "Xhomer Site": false} {
		if isKit(n) != want {
			t.Errorf("isKit(%q) = %v, want %v", n, !want, want)
		}
	}
}

// testRepo is a git repo with a unix and a vms folder
type testRepo struct {
	t         *testing.T
	dir       string
	unix, vms string
}

func newRepo(t *testing.T) testRepo {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	d := t.TempDir()
	r := testRepo{t, d, filepath.Join(d, "unix"), filepath.Join(d, "vms")}
	setDirs(t, r.unix, r.vms)
	r.git(0, "init", "-q", "-b", "master")
	return r
}

// git runs git on a day of January 2026
func (r testRepo) git(day int, args ...string) {
	r.t.Helper()
	c := exec.Command("git", args...)
	c.Dir = r.dir
	when := fmt.Sprintf("2026-01-%02dT12:00:00Z", max(day, 1))
	c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_AUTHOR_DATE="+when,
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com", "GIT_COMMITTER_DATE="+when)
	if b, err := c.CombinedOutput(); err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, b)
	}
}

func (r testRepo) commit(day int) {
	r.t.Helper()
	r.git(day, "add", "-A")
	r.git(day, "commit", "-q", "-m", "x")
}

// link writes a link file, all are alike the way the real ones are
func (r testRepo) link(p, name string) {
	r.t.Helper()
	mkFile(r.t, filepath.Join(r.dir, p), []byte("[InternetShortcut]\r\nURL=http://example.com/mirror/tenox/os/unix/virtual/"+name+"-lemu.tar.lz\r\n"))
}

func (r testRepo) move(from, to string) {
	r.t.Helper()
	to = filepath.Join(r.dir, to)
	if err := os.MkdirAll(filepath.Dir(to), 0755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(r.dir, from), to); err != nil {
		r.t.Fatal(err)
	}
}

// items builds the site and reads its feed, guids has them by title
func (r testRepo) items() (list []string, guids map[string]string) {
	r.t.Helper()
	site, err := generate()
	if err != nil {
		r.t.Fatal(err)
	}
	var f rss
	if err := xml.Unmarshal(site["feed.xml"], &f); err != nil {
		r.t.Fatal(err)
	}
	guids = map[string]string{}
	for _, i := range f.Items {
		d, err := time.Parse(time.RFC1123Z, i.PubDate)
		if err != nil {
			r.t.Error(err)
		}
		list = append(list, fmt.Sprintf("%v %v", d.Day(), i.Title))
		guids[i.Title] = i.GUID.ID
	}
	return list, guids
}

func (r testRepo) want(want ...string) map[string]string {
	r.t.Helper()
	got, guids := r.items()
	if !slices.Equal(got, want) {
		r.t.Errorf("feed has\n%q, want\n%q", got, want)
	}
	return guids
}

func TestFeed(t *testing.T) {
	r := newRepo(t)
	r.link("unix/Apple A∕UX 1.1/LEMU.url", "aux11")
	r.link("unix/Apple A∕UX 1.1/Wiki.url", "wiki")
	r.link("unix/_Draft 1.0/LEMU.url", "draft")
	r.link("vms/DEC VMS 5.5/SIMH.url", "vms55")
	mkPng(t, filepath.Join(r.unix, "Apple A∕UX 1.1", "screenshot.png"), 64, 48)
	r.commit(1)
	first := r.want("1 Apple A/UX 1.1: LEMU", "1 DEC VMS 5.5: SIMH")

	// a new kit on an old card, one that is not in git yet is not on the site
	r.link("unix/Apple A∕UX 1.1/86Box.url", "aux11-86box")
	r.link("unix/Apple A∕UX 1.1/Blog.url", "blog")
	r.commit(2)
	r.link("unix/Later 1.0/LEMU.url", "later")
	r.want("2 Apple A/UX 1.1: 86Box", "1 Apple A/UX 1.1: LEMU", "1 DEC VMS 5.5: SIMH")
	if err := os.RemoveAll(filepath.Join(r.unix, "Later 1.0")); err != nil {
		t.Fatal(err)
	}

	// new names and a changed link are no new kits, a published draft is
	r.move("unix/Apple A∕UX 1.1", "unix/Apple A∕UX 1.1 68k")
	r.move("unix/_Draft 1.0", "unix/Draft 1.0")
	r.link("vms/DEC VMS 5.5/SIMH.url", "vms55-moved")
	r.commit(3)
	renamed := r.want("3 Draft 1.0: LEMU", "2 Apple A/UX 1.1 68k: 86Box", "1 Apple A/UX 1.1 68k: LEMU", "1 DEC VMS 5.5: SIMH")
	if a, b := first["Apple A/UX 1.1: LEMU"], renamed["Apple A/UX 1.1 68k: LEMU"]; a == "" || a != b {
		t.Errorf("guid changed from %q to %q with the name of the card", a, b)
	}

	// the old kit gets a new name and later a new kit takes its place, git does
	// not see the new name if both are in one commit
	r.move("unix/Draft 1.0/LEMU.url", "unix/Draft 1.0/LEMU Vanilla.url")
	r.commit(4)
	r.link("unix/Draft 1.0/LEMU.url", "draft-apps")
	// gone, but git could take the new kit for it
	if err := os.Remove(filepath.Join(r.unix, "Apple A∕UX 1.1 68k", "86Box.url")); err != nil {
		t.Fatal(err)
	}
	r.link("vms/DEC VMS 7.3/SIMH.url", "vms73")
	r.commit(5)
	last := r.want("5 DEC VMS 7.3: SIMH", "5 Draft 1.0: LEMU", "3 Draft 1.0: LEMU Vanilla", "1 Apple A/UX 1.1 68k: LEMU", "1 DEC VMS 5.5: SIMH")
	seen := map[string]bool{}
	for _, g := range last {
		if seen[g] {
			t.Errorf("guid %q is there twice", g)
		}
		seen[g] = true
	}
}

// the same kit with another kind of link file, the way Finder makes them
func TestFeedLinkType(t *testing.T) {
	r := newRepo(t)
	r.link("vms/DEC VMS 5.5/SIMH.url", "vms55")
	r.link("unix/Coherent 3.0/PCem.url", "coherent")
	r.commit(1)
	if err := os.Remove(filepath.Join(r.unix, "Coherent 3.0", "PCem.url")); err != nil {
		t.Fatal(err)
	}
	mkFile(t, filepath.Join(r.unix, "Coherent 3.0", "PCem.desktop"), []byte("[Desktop Entry]\nURL=http://example.com/\n"))
	r.commit(2)
	r.want("1 Coherent 3.0: PCem", "1 DEC VMS 5.5: SIMH")
}

// a pull request that waited is new on the day it is merged, not at the bottom
func TestFeedMerge(t *testing.T) {
	r := newRepo(t)
	r.link("vms/DEC VMS 5.5/SIMH.url", "vms55")
	r.link("unix/One 1.0/LEMU.url", "one")
	r.commit(1)
	r.git(1, "checkout", "-q", "-b", "pr")
	r.link("unix/Pull 1.0/LEMU.url", "pull")
	r.commit(2)
	r.git(2, "checkout", "-q", "master")
	r.link("unix/Two 1.0/LEMU.url", "two")
	r.commit(5)
	r.git(6, "merge", "-q", "--no-ff", "-m", "merge", "pr")
	r.want("2 Pull 1.0: LEMU", "5 Two 1.0: LEMU", "1 DEC VMS 5.5: SIMH", "1 One 1.0: LEMU")
}

func TestFeedShallow(t *testing.T) {
	r := newRepo(t)
	r.link("vms/DEC VMS 5.5/SIMH.url", "vms55")
	r.link("unix/One 1.0/LEMU.url", "one")
	r.commit(1)
	r.link("unix/Two 1.0/LEMU.url", "two")
	r.commit(2)
	r.git(2, "clone", "-q", "--depth", "1", "file://"+filepath.ToSlash(r.dir), "clone")
	setDirs(t, filepath.Join(r.dir, "clone", "unix"), filepath.Join(r.dir, "clone", "vms"))
	if _, err := generate(); err == nil || !strings.Contains(err.Error(), "--unshallow") {
		t.Errorf("a shallow clone makes every kit new, got error %v", err)
	}
}

func TestFeedXML(t *testing.T) {
	var kits []newKit
	for i := range feedSize + 5 {
		kits = append(kits, newKit{added: added{GUID: fmt.Sprint("g", i), Commit: i}, Card: fmt.Sprint("AT&T <b> Ünix ", i), Link: "▶️ Web",
			URL: "http://example.com/a b?x=1&y=2", Page: siteURL + "#x", Shot: siteURL + "img/x_m.jpg"})
	}
	b, err := feed(kits)
	if err != nil {
		t.Fatal(err)
	}
	if i := slices.IndexFunc(b, func(c byte) bool { return c > 127 }); i >= 0 {
		t.Errorf("non-ascii at %v", i)
	}
	var f rss
	if err := xml.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Items) != feedSize {
		t.Fatalf("%v items, want %v", len(f.Items), feedSize)
	}
	i := f.Items[0]
	if want := fmt.Sprintf("AT&T <b> Ünix %v: ▶️ Web", feedSize+4); i.Title != want || i.Link != siteURL+"#x" || i.GUID.IsPermaLink {
		t.Errorf("first item %+v, want title %q", i, want)
	}
	for _, s := range []string{`<img src="http://www.unixzoo.com/img/x_m.jpg" alt="AT&amp;T &lt;b&gt; Ünix`, `<a href="http://example.com/a%20b?x=1&amp;y=2">▶️ Web</a>`} {
		if !strings.Contains(i.Description, s) {
			t.Errorf("description %q is missing %q", i.Description, s)
		}
	}
}

// the feed links to the cards, so each needs its anchor
func TestAnchors(t *testing.T) {
	site, tiles, err := build([]card{{Title: "Dell Unix 2.2"}, {Title: "Dell Unix 2-2"}}, frame{}, 2, 160)
	if err != nil {
		t.Fatal(err)
	}
	for i, id := range []string{"dell-unix-2-2", "dell-unix-2-2-2"} {
		if tiles[i].ID != id || !strings.Contains(string(site["index.html"]), `<a name="`+id+`"></a>`) {
			t.Errorf("card %v has id %q, want %q with an anchor", i, tiles[i].ID, id)
		}
	}
}
