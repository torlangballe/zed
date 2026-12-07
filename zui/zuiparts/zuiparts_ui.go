//go:build zui

package zuiparts

import (
	"context"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/torlangballe/zed/zui/zview"
	"github.com/torlangballe/zed/zutil/zgeo"
	"github.com/torlangballe/zed/zutil/zlog"
	"github.com/torlangballe/zed/zutil/zstr"
)

// childrenGetter is zcontainer.ChildrenOwner, which can't be imported here.
type childrenGetter interface {
	GetChildren(includeCollapsed bool) []zview.View
}

// SearchPartOwner finds its child for the first crumb(s) in crumbPath, and returns the crumbs after all of the
// child's crumbs, including its own if it has one (see ExtractOwnCrumb). If the child isn't created, like a row
// scrolled out of view, it returns nil, and dir can be set to which side of it the child is, like Top or Bottom.
type SearchPartOwner interface {
	FindChildWithCrumbs(rootView zview.View, crumbPath string) (child zview.View, crumbPathLeft string, dir zgeo.Alignment)
}

// Navigator is a view that shows a child within it, like selecting a tab or selecting and scrolling to a row.
// MakeViewAtCrumbPathVisible calls NavigateWithin on every Navigator in the path, whether the child exists yet or not.
// NavigateWithin takes the crumbs it needs from the start of crumbPath, including the child's own (see
// ExtractOwnCrumb), and calls done with the shown child (nil if not found) and the crumbs left. searchText is what was searched for, if any, so it can be highlighted.
type Navigator interface {
	NavigateWithin(crumbPath, searchText string, done func(subView zview.View, crumbPathLeft string))
}

var (
	GUIRoot zview.View
)

// searchPartOwnerFor returns view as a SearchPartOwner, or its sub part if that is one, or nil.
func searchPartOwnerFor(view zview.View) SearchPartOwner {
	spo, _ := view.(SearchPartOwner)
	if spo != nil {
		return spo
	}
	owner, _ := view.(zview.SubPartOwner)
	if owner != nil {
		spo, _ = owner.GetSubPart().(SearchPartOwner)
	}
	return spo
}

// subPartView returns view's sub part if it has one.
func subPartView(view zview.View) any {
	owner, _ := view.(zview.SubPartOwner)
	if owner == nil {
		return nil
	}
	return owner.GetSubPart()
}

// NavigatorFor returns view as a Navigator, or its sub part (like a MenuedOwner) if that is one, or nil.
func NavigatorFor(view zview.View) Navigator {
	n, _ := view.(Navigator)
	if n != nil {
		return n
	}
	spo, _ := view.(zview.SubPartOwner)
	if spo != nil {
		n, _ = spo.GetSubPart().(Navigator)
	}
	return n
}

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

// WithSearchItemsMode calls f with IsGettingSearchItems true, so what only creates items that apply right now, like
// actions that need a selection, creates all of them, as when searching. f must be short and not wait for anything.
func WithSearchItemsMode(f func()) {
	old := isSearching
	isSearching = true
	defer func() { isSearching = old }()
	f()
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

// ExtractOwnCrumb returns crumbPath without its first crumb if it is view's name.
// A SearchPartOwner uses it on a child it returns when the child's own search item adds a crumb after the
// owner's crumb for it, like a tab's content view after the tab id, so both crumbs are off the path.
func ExtractOwnCrumb(view zview.View, crumbPath string) string {
	pathLeft := crumbPath
	if ExtractCrumb(&pathLeft) == view.ObjectName() {
		return pathLeft
	}
	return crumbPath
}

// FindChildWithCrumbs finds the deepest existing view for crumbPath, with the crumbs not found left.
// If it stops at a view whose child isn't created, dir is which side of the view the child is, if known.
func FindChildWithCrumbs(rootView zview.View, crumbPath string) (child zview.View, crumbPathLeft string, dir zgeo.Alignment) {
	return findChildWithCrumbs(rootView, crumbPath, false)
}

// findChildWithCrumbs is FindChildWithCrumbs, but if stopAtNavigator is set, it returns the first Navigator
// in the path, with the crumbs left after it, so it can navigate within itself.
func findChildWithCrumbs(rootView zview.View, crumbPath string, stopAtNavigator bool) (child zview.View, crumbPathLeft string, dir zgeo.Alignment) {
	// zlog.Info("FindChildWithCrumbs:", crumbPath)
	// fullCrumbPath := crumbPath
	if zstr.HasPrefix(crumbPath, CrumbURLPrefix, &crumbPath) {
		if rootView == nil {
			rootView = GUIRoot
		}
	}
	if strings.HasPrefix(crumbPath, "/") {
		zlog.Error("Crumb Path starts with / but not zui://")
		return nil, "", zgeo.AlignmentNone
	}
	// A view's crumbs are always off crumbPath when it's reached: taken here when found by name, or by the
	// SearchPartOwner that returns it. The root view's crumb is never in the path.
	view := rootView
	var found zview.View
	for {
		if stopAtNavigator {
			if NavigatorFor(view) != nil {
				return view, crumbPath, zgeo.AlignmentNone
			}
		}
		spo := searchPartOwnerFor(view)
		if spo != nil {
			child, pathLeft, childDir := spo.FindChildWithCrumbs(view, crumbPath)
			if child != nil {
				found = child
				view = found
				crumbPath = pathLeft
				continue
			}
			return view, crumbPath, childDir
		}
		if sub, _ := subPartView(view).(zview.View); sub != nil { // a view that isn't in the hierarchy, like an open dialog
			if pathLeft := ExtractOwnCrumb(sub, crumbPath); pathLeft != crumbPath {
				return findChildWithCrumbs(sub, pathLeft, stopAtNavigator)
			}
		}
		if _, isContainer := view.(childrenGetter); !isContainer {
			return view, crumbPath, zgeo.AlignmentNone // can't go further into a view without children, like a tab button
		}
		pathWithCrumb := crumbPath // returned if crumb's view isn't found, so crumb is left too
		crumb := ExtractCrumb(&crumbPath)
		// zlog.Info("FindChildWithCrumbs2:", crumbPath, "crumb:", crumb)
		if crumb == "" {
			return found, "", zgeo.AlignmentNone
		}
		// zlog.Info("FindChildWithCrumbs3:", crumbPath, "crumb:", crumb, view.Native().Hierarchy())
		toEnd := ViewRangeChildrenFunc(view, false, false, func(child zview.View) bool {
			if child.ObjectName() == crumb {
				found = child
				return false
			}
			return true
		})
		if toEnd {
			// zlog.Error("View for crumb not found:", crumb, "crumbs:", crumbPath, found != nil, "from:", view.ObjectName(), "full:", fullCrumbPath)
			return found, pathWithCrumb, zgeo.AlignmentNone
		}
		view = found
	}
}

func MakeViewAtCrumbPathVisible(rootView zview.View, crumbsPath, searchText string, markSeconds float64, got func(zview.View, error)) {
	if crumbsPath == "" && rootView != nil { // a Navigator's done gave a view with no crumbs left, like a popup's row
		if got != nil {
			got(rootView, nil)
		}
		return
	}
	child, crumbsLeft, _ := findChildWithCrumbs(rootView, crumbsPath, true)
	if child == nil {
		err := zlog.Error("View not found:", crumbsPath)
		if got != nil {
			got(nil, err)
		}
		return
	}
	if crumbsLeft == "" {
		if got != nil {
			got(child, nil)
		}
		return
	}
	n := NavigatorFor(child)
	if n != nil {
		n.NavigateWithin(crumbsLeft, searchText, func(subView zview.View, subCrumbsLeft string) {
			if subView == nil {
				err := zlog.Error("Couldn't navigate into:", child.ObjectName(), crumbsLeft)
				if got != nil {
					got(nil, err)
				}
				return
			}
			MakeViewAtCrumbPathVisible(subView, subCrumbsLeft, searchText, markSeconds, got)
		})
		return
	}
	ExtractCrumb(&crumbsLeft)
	child.Native().ClickAll()
	for i := range 20 {
		zlog.Info(i, "Crumb ClickAll Wait:", child.ObjectName(), crumbsLeft)
		time.Sleep(time.Millisecond * 100)
		opened, _, _ := FindChildWithCrumbs(child, crumbsLeft)
		if opened != nil {
			zstr.ExtractStringTilSeparator(&crumbsLeft, "/")
			MakeViewAtCrumbPathVisible(opened, crumbsLeft, searchText, markSeconds, got)
			return
		}
	}
	err := zlog.Error("Couldn't open view to navigate:", crumbsLeft)
	if got != nil {
		got(nil, err)
	}
}

var (
	searchLock            sync.Mutex
	isSearching           bool
	ViewRangeChildrenFunc func(view zview.View, subViews, includeCollapsed bool, foreach func(view zview.View) bool) bool
)
