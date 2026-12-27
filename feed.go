package main

import (
	"bytes"
	"cmp"
	"encoding/xml"
	"errors"
	"fmt"
	"html/template"
	"log"
	"maps"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// feed.xml is an RSS feed of the new kits of all sections. Nobody writes it:
// the git history knows when each link file was added.

const (
	siteURL  = "http://www.unixzoo.com/" // a feed needs full urls
	feedSize = 30                        // items, readers remember the older ones
)

// notKit has the words of link names that are about a kit and not a kit, eg:
// Wiki, Blog LEMU, Xhomer Site
var notKit = map[string]bool{"wiki": true, "blog": true, "github": true, "gh": true, "site": true}

func isKit(name string) bool {
	return !slices.ContainsFunc(strings.Fields(strings.ToLower(name)), func(w string) bool { return notKit[w] })
}

// linkID is a link of a card, by the names the site shows
type linkID struct{ Card, Link string }

// added is when a link came to the site
type added struct {
	GUID   string // stays the same when the card or the link gets a new name
	Time   time.Time
	Commit int // place in the history, a merged commit can have an old time
}

// linkHistory finds when each link in a content folder was added. A folder
// that is not in git has no history.
func linkHistory(dir string) (map[linkID]added, error) {
	b, err := git(dir, "rev-parse", "--is-shallow-repository", "--show-prefix")
	if err != nil {
		log.Printf("no new kits from %v in the feed: %v", dir, err)
		return nil, nil
	}
	shallow, prefix, _ := strings.Cut(string(b), "\n")
	// all the links would look new, and go out to everybody again
	if shallow == "true" {
		return nil, fmt.Errorf("%v: the feed needs the full git history, run: git fetch --unshallow", dir)
	}
	// only a file that did not change is a rename: the link files are so alike
	// that git takes a new one for an old one
	b, err = git(dir, "log", "-z", "--topo-order", "--reverse", "--format=%x01%H %ct",
		"--name-status", "--find-renames=100%", "--diff-filter=ARD")
	if err != nil {
		return nil, err
	}
	all, err := parseHistory(b)
	if err != nil {
		return nil, err
	}
	links := map[linkID]added{}
	for p, a := range all {
		if path.Dir(path.Dir(p)) == path.Clean(strings.TrimSpace(prefix)) {
			links[linkID{title(path.Base(path.Dir(p))), title(path.Base(p))}] = a
		}
	}
	return links, nil
}

// git runs a git command in a folder
func git(dir string, args ...string) ([]byte, error) {
	c := exec.Command("git", args...)
	c.Dir = dir
	b, err := c.Output()
	var x *exec.ExitError
	if errors.As(err, &x) {
		err = fmt.Errorf("git %v: %s", args[0], bytes.TrimSpace(x.Stderr))
	}
	return b, err
}

// parseHistory reads the git log of linkHistory, oldest commit first. It
// returns the link files there are at the end, without the file extension: a
// .webloc instead of a .url is not a new kit.
func parseHistory(b []byte) (map[string]added, error) {
	links := map[string]added{}
	f := strings.Split(strings.TrimSuffix(string(b), "\x00"), "\x00")
	next := func() string {
		if len(f) == 0 {
			return ""
		}
		s := f[0]
		f = f[1:]
		return strings.TrimPrefix(s, "\n")
	}
	for n := 0; len(f) > 0; n++ {
		head := next()
		if head == "" {
			continue
		}
		hash, sec, _ := strings.Cut(strings.TrimPrefix(head, "\x01"), " ")
		t, err := strconv.ParseInt(sec, 10, 64)
		if err != nil || head[0] != 1 {
			return nil, fmt.Errorf("can not read the git log at %q", head)
		}
		// names can swap in one commit, so look them up as they were before it
		before := maps.Clone(links)
		now := map[string]added{}
		for len(f) > 0 && !strings.HasPrefix(f[0], "\x01") {
			op, from := next(), next()
			to := from
			if strings.HasPrefix(op, "R") {
				to = next()
			}
			old, wasLive := linkPath(from)
			if op != "A" && wasLive {
				delete(links, old)
			}
			p, live := linkPath(to)
			if op == "D" || !live {
				continue
			}
			a, ok := before[old]
			if !ok {
				a = added{GUID: hash + "/" + p, Time: time.Unix(t, 0).UTC(), Commit: n}
			}
			now[p] = a
		}
		maps.Copy(links, now)
	}
	return links, nil
}

// linkPath cuts the extension off the path of a link file, false if it is some
// other file or a draft, eg: _Foo
func linkPath(p string) (string, bool) {
	ext := path.Ext(p)
	return strings.TrimSuffix(p, ext), linkExt[strings.ToLower(ext)] && !slices.ContainsFunc(strings.Split(p, "/"), skip)
}

// newKit is an item of the feed
type newKit struct {
	added
	Card, Link string
	URL        template.URL
	Page, Shot string // urls of the card and its screenshot, no screenshot if empty
}

// newKits lists the kits of a section that are in the git history
func newKits(s section, tiles []tile) ([]newKit, error) {
	links, err := linkHistory(filepath.Clean(s.Dir))
	if err != nil {
		return nil, err
	}
	var kits []newKit
	for _, t := range tiles {
		for _, l := range t.Links {
			a, ok := links[linkID{t.Title, l.Name}]
			if !ok || !isKit(l.Name) {
				continue
			}
			k := newKit{added: a, Card: t.Title, Link: l.Name, URL: l.URL, Page: siteURL + s.Out + "#" + t.ID}
			if t.Big != "" {
				k.Shot = siteURL + s.Out + t.Big
			}
			kits = append(kits, k)
		}
	}
	return kits, nil
}

type rssItem struct {
	Title       string  `xml:"title"`
	Link        string  `xml:"link"`
	GUID        rssGUID `xml:"guid"`
	PubDate     string  `xml:"pubDate"`
	Description string  `xml:"description"`
}

type rssGUID struct {
	IsPermaLink bool   `xml:"isPermaLink,attr"`
	ID          string `xml:",chardata"`
}

type rssSelf struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr"`
	Type string `xml:"type,attr"`
}

type rss struct {
	XMLName     xml.Name  `xml:"rss"`
	Version     string    `xml:"version,attr"`
	Atom        string    `xml:"xmlns:atom,attr"`
	Title       string    `xml:"channel>title"`
	Link        string    `xml:"channel>link"`
	Description string    `xml:"channel>description"`
	Language    string    `xml:"channel>language"`
	Self        rssSelf   `xml:"channel>atom:link"`
	Items       []rssItem `xml:"channel>item"`
}

var itemHTML = template.Must(template.New("item").Parse(
	`{{with .Shot}}<p><a href="{{$.Page}}"><img src="{{.}}" alt="{{$.Card}}"></a></p>{{end}}<p>{{.Card}}: <a href="{{.URL}}">{{.Link}}</a></p>`))

// feed makes the RSS feed, newest kit first
func feed(kits []newKit) ([]byte, error) {
	kits = slices.Clone(kits)
	slices.SortFunc(kits, func(a, b newKit) int {
		return cmp.Or(cmp.Compare(b.Commit, a.Commit), natCmp(a.Card, b.Card), natCmp(a.Link, b.Link))
	})
	r := rss{
		Version:     "2.0",
		Atom:        "http://www.w3.org/2005/Atom",
		Title:       "UNIX ZOO",
		Link:        siteURL,
		Description: "New ready to run Unix and VMS virtual machines",
		Language:    "en",
		Self:        rssSelf{siteURL + "feed.xml", "self", "application/rss+xml"},
	}
	for _, k := range kits[:min(len(kits), feedSize)] {
		var d bytes.Buffer
		if err := itemHTML.Execute(&d, k); err != nil {
			return nil, err
		}
		r.Items = append(r.Items, rssItem{
			Title:       k.Card + ": " + k.Link,
			Link:        k.Page,
			GUID:        rssGUID{ID: k.GUID},
			PubDate:     k.Time.Format(time.RFC1123Z),
			Description: d.String(),
		})
	}
	b, err := xml.MarshalIndent(r, "", " ")
	return ascii([]byte(xml.Header + string(b) + "\n")), err
}
