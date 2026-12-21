package app

import "slices"

// pageKeep is how a page was left: what its songs were searched for and
// how they were sorted, and where it was scrolled. Gone back to (or
// forward), it shows so again. A playlist searched, a singer clicked in
// the results, and back: the playlist came back whole and at its top,
// the search gone (#100).
type pageKeep struct {
	route      route
	query      string
	sort       int
	album      string
	indexOpen  bool
	indexQuery string
	row        int     // the first row of the song list shown
	pageY      float32 // how far the page was scrolled
}

// keepPage notes how the page open is left, as another opens over it.
func (a *app) keepPage() {
	r := a.route
	k := pageKeep{route: r, pageY: a.pageScroll.Y}
	if v := &a.plView; v.route == r {
		k.query, k.sort, k.album = v.query, v.sort, v.album
		k.indexOpen, k.indexQuery = v.indexOpen, v.indexQuery
	}
	if a.scrolled == r {
		k.row, _ = a.trackList.Visible()
	}
	a.keeps = slices.DeleteFunc(a.keeps, func(o pageKeep) bool { return o.route == r })
	a.keeps = append(a.keeps, k)
	// Only pages back or forward can be gone to again.
	a.keeps = slices.DeleteFunc(a.keeps, func(o pageKeep) bool {
		return o.route != r && !slices.Contains(a.history, o.route) && !slices.Contains(a.forward, o.route)
	})
}

// restorePage shows the page of r, just gone back or forward to, as it was
// left: searched, sorted and scrolled.
func (a *app) restorePage(r route) {
	i := slices.IndexFunc(a.keeps, func(o pageKeep) bool { return o.route == r })
	if i < 0 {
		return
	}
	k := a.keeps[i]
	a.plView = plView{route: r, query: k.query, sort: k.sort, album: k.album, indexOpen: k.indexOpen, indexQuery: k.indexQuery}
	a.restoreY, a.keepRow = k.pageY, k.row
}
