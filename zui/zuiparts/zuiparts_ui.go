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

var (
	GUIRoot zview.View
)

// GetSearchItems searches root and its children for searchText.
// Only one search runs at a time: a new one waits for the previous (normally cancelled) one to stop.
// Cancel ctx to stop the search; a cancelled search returns nil.
// contextChars is the max characters in Pre+Match+Post of each match.
func GetSearchItems(ctx context.Context, searchText string, contextChars int, root zview.View) []*SearchItem {
	searchLock.Lock()
	defer searchLock.Unlock()
	if ctx.Err() != nil {
		return nil
	}
	isSearching = true
	defer func() { isSearching = false }()

	parent := &SearchItem{ContextChars: contextChars}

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

func PathsForView(v zview.View) (crumbs, readable string) {
	crumbs = CrumbURLPrefix
	pathsForView(v, &crumbs, &readable)
	return crumbs, readable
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
	parent := v.Native().Parent()
	if parent == nil {
		return // we bail even bore adding root crumb, as that shall be just /
	}
	crumb := url.PathEscape(s.Crumb) // escaped separately, so a / in a crumb doesn't split it
	if *crumbs != "" {
		crumb += "/" + *crumbs
	}
	*crumbs = crumb
	pathsForView(parent, crumbs, readable)
}

func FindChildWithCrumbs(root zview.View, crumbPath string) (child zview.View, crumbPathLeft string) {
	if root == nil {
		root = GUIRoot
	}
	view := root
	parts := strings.Split(crumbPath, "/")
	for i, part := range parts {
		crumb, err := url.PathUnescape(part)
		if err != nil {
			crumb = part // badly escaped: use it as is
		}
		view, _ = ContainerOwnerFindViewWithNameFunc(view, crumb, false)
		if view == nil {
			return nil, strings.Join(parts[i+1:], "/")
		}
	}
	return view, ""
}

func MakeViewAtCrumbPathVisible(crumbPath, markSeconds float64) error {
	return nil
}

var (
	searchLock                         sync.Mutex
	isSearching                        bool
	ContainerOwnerFindViewWithNameFunc func(view zview.View, name string, recursive bool) (zview.View, int)
)
