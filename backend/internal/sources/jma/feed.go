package jma

import (
	"encoding/xml"
	"fmt"
	"regexp"
	"strings"
)

// entry is one Atom entry that links a typhoon forecast file.
type entry struct {
	Link    string
	Updated string
}

// typhoonFile matches the data files of the five-day typhoon forecast
// (VPTW60 to VPTW65, one slot per storm), by code rather than title.
var typhoonFile = regexp.MustCompile(`_VPTW6[0-5]_[^/]*\.xml$`)

type atomFeed struct {
	XMLName xml.Name
	Entries []struct {
		Updated string `xml:"updated"`
		Links   []struct {
			Href string `xml:"href,attr"`
		} `xml:"link"`
	} `xml:"entry"`
}

// parseFeed returns the feed's typhoon forecast entries and how many
// entries of any product it holds. A body that is not an Atom feed is an
// error; a feed with no typhoon entries is not.
func parseFeed(b []byte) ([]entry, int, error) {
	var f atomFeed
	if err := xml.Unmarshal(b, &f); err != nil {
		return nil, 0, fmt.Errorf("jma feed: %w", err)
	}
	if f.XMLName.Local != "feed" {
		return nil, 0, fmt.Errorf("jma feed: root <%s>, not an Atom feed", f.XMLName.Local)
	}
	var out []entry
	for _, e := range f.Entries {
		for _, l := range e.Links {
			if href := strings.TrimSpace(l.Href); typhoonFile.MatchString(href) {
				out = append(out, entry{Link: href, Updated: strings.TrimSpace(e.Updated)})
			}
		}
	}
	return out, len(f.Entries), nil
}
