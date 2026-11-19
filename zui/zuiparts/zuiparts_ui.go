//go:build zui

package zuiparts

import (
	"context"
	"net/url"
	"reflect"
	"strings"
	"sync"

	"github.com/torlangballe/zed/zui/zview"
	"github.com/torlangballe/zed/zutil/zlog"
)

type GUIPartOpener interface {
	OpenGUIFromPath(path string) bool
}

var (
	PartOpener GUIPartOpener
)

var (
	searchLock  sync.Mutex
	isSearching bool
)

// GetSearchItems searches root and its children for searchText.
// Only one search runs at a time: a new one waits for the previous (normally cancelled) one to stop.
// Cancel ctx to stop the search; a cancelled search returns nil.
func GetSearchItems(ctx context.Context, searchText string, root zview.View) []*SearchItem {
	searchLock.Lock()
	defer searchLock.Unlock()
	if ctx.Err() != nil {
		return nil
	}
	isSearching = true
	defer func() { isSearching = false }()

	parent := &SearchItem{}

	adder, _ := root.(SearchItemsAdder)
	zlog.Assert(adder != nil, reflect.TypeOf(root))

	recursive := true
	adder.AddSearchItems(ctx, parent, strings.TrimSpace(searchText), recursive) // add root here?
	if ctx.Err() != nil {
		return nil
	}
	return parent.Children
}

// IsGettingSearchItems is true while GetSearchItems is running.
func IsGettingSearchItems() bool {
	return isSearching
}

func AddedCrumbURLPrefix(crumbs string) string {
	return "zcrumbs/" + crumbs
}

func PathsForView(v zview.View) (crumbs, readable string) {
	pathsForView(v, &crumbs, &readable)
	surl := AddedCrumbURLPrefix(crumbs)
	return surl, readable
}

func pathsForView(v zview.View, crumbs, readable *string) {
	var s SearchItem
	adder, _ := v.(SearchItemsAdder)
	if adder != nil {
		var p SearchItem
		adder.AddSearchItems(context.Background(), &p, "", false)
		if len(p.Children) != 0 {
			s = *p.Children[0]
		} else {
			s.Crumb = v.ObjectName() // Label/Button only add an item if it matches, which it never does with no search words
		}
		if s.Title != "" {
			if *readable != "" {
				*readable = s.Title + ":" + *readable
			} else {
				*readable = s.Title
			}
		}
	} else {
		s.Crumb = v.ObjectName()
	}
	crumb := url.PathEscape(s.Crumb) // escaped separately, so a / in a crumb doesn't split it
	if *crumbs != "" {
		crumb += "/" + *crumbs
	}
	*crumbs = crumb
	parent := v.Native().Parent()
	if parent != nil {
		pathsForView(parent, crumbs, readable)
	}
}
