package app

import (
	"sync"

	"github.com/egoist/mygo/ui"
)

// Icons drawn on a 24-point grid, in the color of the text: transport
// controls filled, the rest in a 1.75-point stroke.

func strokeIcon(paths string) *ui.SVG {
	s := strokeSVG(paths, "1.75")
	strokeSources.Store(s, paths)
	return s
}

func strokeSVG(paths, width string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="` + width + `" stroke-linecap="round" stroke-linejoin="round">` + paths + `</svg>`))
}

// strokeSources are the paths of the stroked icons, and crispIcons those
// icons in a 2-point stroke, as crisp makes them.
var strokeSources, crispIcons sync.Map

// crisp is icon, a stroked one, in a 2-point stroke: drawn 16 DIPs, it is
// as heavy as at 18 in its own 1.75, and on a screen at 150 % its grid is
// the screen's pixels, every line on whole pixels, sharp. At 18 DIPs, 27
// pixels, a line lay across three, soft at both sides, which looked
// pixelated in the player bar (2026-12-01). Other icons come back as they
// are.
func crisp(icon *ui.SVG) *ui.SVG {
	if c, ok := crispIcons.Load(icon); ok {
		return c.(*ui.SVG)
	}
	paths, ok := strokeSources.Load(icon)
	if !ok {
		return icon
	}
	c, _ := crispIcons.LoadOrStore(icon, strokeSVG(paths.(string), "2"))
	return c.(*ui.SVG)
}

// roundFillIcon fills paths and strokes their edge as strokeIcon does, so
// that the shape filled is as big as its outline, its corners as round.
func roundFillIcon(paths string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round">` + paths + `</svg>`))
}

func fillIcon(paths string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor">` + paths + `</svg>`))
}

var (
	iconPlay  = fillIcon(`<path d="M7 4.6v14.8c0 .8.9 1.3 1.6.9l12-7.4c.6-.4.6-1.3 0-1.7l-12-7.4C7.9 3.3 7 3.8 7 4.6z"/>`)
	iconPause = fillIcon(`<rect x="5.5" y="4" width="4.5" height="16" rx="1.4"/><rect x="14" y="4" width="4.5" height="16" rx="1.4"/>`)
	iconNext  = fillIcon(`<path d="M3 5.6v12.8c0 .8.9 1.3 1.6.8l9.4-6.4c.6-.4.6-1.2 0-1.6L4.6 4.8C3.9 4.3 3 4.8 3 5.6z"/><path d="M12 5.6v12.8c0 .8.9 1.3 1.6.8l9.4-6.4c.6-.4.6-1.2 0-1.6l-9.4-6.4c-.7-.5-1.6 0-1.6.8z" transform="translate(-1.5 0)"/>`)
	iconPrev  = fillIcon(`<g transform="matrix(-1 0 0 1 24 0)"><path d="M3 5.6v12.8c0 .8.9 1.3 1.6.8l9.4-6.4c.6-.4.6-1.2 0-1.6L4.6 4.8C3.9 4.3 3 4.8 3 5.6z"/><path d="M12 5.6v12.8c0 .8.9 1.3 1.6.8l9.4-6.4c.6-.4.6-1.2 0-1.6l-9.4-6.4c-.7-.5-1.6 0-1.6.8z" transform="translate(-1.5 0)"/></g>`)

	iconShuffle   = strokeIcon(`<path d="M2 18h1.4c1.3 0 2.5-.6 3.3-1.7l6.1-8.6c.8-1.1 2-1.7 3.3-1.7H22"/><path d="m18 2 4 4-4 4"/><path d="M2 6h1.9c1.5 0 2.9.9 3.6 2.2"/><path d="M22 18h-5.9c-1.3 0-2.6-.7-3.3-1.8l-.5-.8"/><path d="m18 14 4 4-4 4"/>`)
	iconRepeat    = strokeIcon(`<path d="m17 2 4 4-4 4"/><path d="M3 11v-1a4 4 0 0 1 4-4h14"/><path d="m7 22-4-4 4-4"/><path d="M21 13v1a4 4 0 0 1-4 4H3"/>`)
	iconRefresh   = strokeIcon(`<path d="M21 12a9 9 0 1 1-2.64-6.36L21 8"/><path d="M21 3v5h-5"/>`)
	iconOrder     = strokeIcon(`<path d="M3 6h13"/><path d="M3 12h9"/><path d="M3 18h9"/><path d="M18 8v12"/><path d="m15 17 3 3 3-3"/>`)
	iconRepeat1   = strokeIcon(`<path d="m17 2 4 4-4 4"/><path d="M3 11v-1a4 4 0 0 1 4-4h14"/><path d="m7 22-4-4 4-4"/><path d="M21 13v1a4 4 0 0 1-4 4H3"/><path d="M11 10h1v4"/>`)
	iconVolume    = strokeIcon(`<path d="M11 4.7a.7.7 0 0 0-1.2-.5L6.4 7.6A1.4 1.4 0 0 1 5.4 8H3a1 1 0 0 0-1 1v6a1 1 0 0 0 1 1h2.4a1.4 1.4 0 0 1 1 .4l3.4 3.4a.7.7 0 0 0 1.2-.5z"/><path d="M16 9a5 5 0 0 1 0 6"/><path d="M19.4 18.4a9 9 0 0 0 0-12.8"/>`)
	iconVolumeLow = strokeIcon(`<path d="M11 4.7a.7.7 0 0 0-1.2-.5L6.4 7.6A1.4 1.4 0 0 1 5.4 8H3a1 1 0 0 0-1 1v6a1 1 0 0 0 1 1h2.4a1.4 1.4 0 0 1 1 .4l3.4 3.4a.7.7 0 0 0 1.2-.5z"/><path d="M16 9a5 5 0 0 1 0 6"/>`)
	iconMute      = strokeIcon(`<path d="M11 4.7a.7.7 0 0 0-1.2-.5L6.4 7.6A1.4 1.4 0 0 1 5.4 8H3a1 1 0 0 0-1 1v6a1 1 0 0 0 1 1h2.4a1.4 1.4 0 0 1 1 .4l3.4 3.4a.7.7 0 0 0 1.2-.5z"/><line x1="22" x2="16" y1="9" y2="15"/><line x1="16" x2="22" y1="9" y2="15"/>`)
	iconClipboard = strokeIcon(`<rect x="6" y="4.5" width="12" height="16" rx="2"/><path d="M9.5 4.5V3h5v1.5"/><path d="M9.5 11h5"/><path d="M9.5 14.5h3"/>`)
	iconTogether  = strokeIcon(`<circle cx="9" cy="12" r="6"/><circle cx="15" cy="12" r="6"/>`)
	iconSearch    = strokeIcon(`<circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/>`)
	iconHome      = strokeIcon(`<path d="M12 3 4 9v11a1 1 0 0 0 1 1h4v-6h6v6h4a1 1 0 0 0 1-1V9z"/>`)
	iconCharts    = strokeIcon(`<path d="M4 20V10"/><path d="M10 20V4"/><path d="M16 20v-7"/><path d="M22 20H2"/>`)
	iconQueue     = strokeIcon(`<path d="M16 5H3"/><path d="M11 12H3"/><path d="M11 19H3"/><path d="M21 16V5"/><circle cx="18" cy="16" r="3"/>`)
	iconLyrics    = strokeIcon(`<path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/><path d="M8 9h8"/><path d="M8 13h5"/>`)
	iconReorder   = strokeIcon(`<path d="M5.5 4v16"/><path d="m2.5 7 3-3 3 3"/><path d="m2.5 17 3 3 3-3"/><path d="M13 6h8"/><path d="M13 12h8"/><path d="M13 18h8"/>`)
	iconRename    = strokeIcon(`<path d="M12 20h9"/><path d="M16.4 3.6a2.1 2.1 0 0 1 3 3L7.2 18.8 3 20l1.2-4.2z"/>`)
	iconDown      = strokeIcon(`<path d="m6 9 6 6 6-6"/>`)
	iconUp        = strokeIcon(`<path d="m18 15-6-6-6 6"/>`)
	iconBack      = strokeIcon(`<path d="m15 18-6-6 6-6"/>`)
	iconForward   = strokeIcon(`<path d="m9 18 6-6-6-6"/>`)
	iconNote      = strokeIcon(`<path d="M9 18V5l12-2v13"/><circle cx="6" cy="18" r="3"/><circle cx="18" cy="16" r="3"/>`)
	iconHeart     = strokeIcon(`<path d="M12 20.5c-.35 0-.7-.12-.98-.37C7.1 16.7 2.5 13.05 2.5 8.85 2.5 5.95 4.75 3.75 7.55 3.75c1.8 0 3.35.9 4.45 2.4 1.1-1.5 2.65-2.4 4.45-2.4 2.8 0 5.05 2.2 5.05 5.1 0 4.2-4.6 7.85-8.52 11.28-.28.25-.63.37-.98.37z"/>`)
	iconHeartFill = roundFillIcon(`<path d="M12 20.5c-.35 0-.7-.12-.98-.37C7.1 16.7 2.5 13.05 2.5 8.85 2.5 5.95 4.75 3.75 7.55 3.75c1.8 0 3.35.9 4.45 2.4 1.1-1.5 2.65-2.4 4.45-2.4 2.8 0 5.05 2.2 5.05 5.1 0 4.2-4.6 7.85-8.52 11.28-.28.25-.63.37-.98.37z"/>`)
	iconUser      = strokeIcon(`<circle cx="12" cy="8" r="4"/><path d="M4 21a8 8 0 0 1 16 0"/>`)
	iconPodcast   = strokeIcon(`<rect x="9" y="2" width="6" height="12" rx="3"/><path d="M19 10v1a7 7 0 0 1-14 0v-1"/><path d="M12 18v4"/>`)
	iconFolder    = strokeIcon(`<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/><path d="M10 16v-5l5-1v4"/><circle cx="8.5" cy="16" r="1.5"/><circle cx="13.5" cy="14" r="1.5"/>`)
	iconLibrary   = strokeIcon(`<path d="M4.5 4v16"/><path d="M8.5 4v16"/><circle cx="16" cy="12.5" r="5.5"/><circle cx="16" cy="12.5" r="1.2"/>`)
	iconUpload    = strokeIcon(`<path d="M12 15V5"/><path d="m7.5 9.5 4.5-4.5 4.5 4.5"/><path d="M4 15v4a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-4"/>`)
	iconDownload  = strokeIcon(`<path d="M12 3v10"/><path d="m7.5 8.5 4.5 4.5 4.5-4.5"/><path d="M4 15v4a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-4"/>`)
	iconHeadset   = strokeIcon(`<path d="M3 14h3a2 2 0 0 1 2 2v3a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-7a9 9 0 0 1 18 0v7a2 2 0 0 1-2 2h-1a2 2 0 0 1-2-2v-3a2 2 0 0 1 2-2h3"/>`)
)

var (
	iconRadio   = strokeIcon(`<circle cx="12" cy="12" r="2"/><path d="M16.24 7.76a6 6 0 0 1 0 8.49"/><path d="M7.76 16.24a6 6 0 0 1 0-8.49"/><path d="M19.07 4.93a10 10 0 0 1 0 14.14"/><path d="M4.93 19.07a10 10 0 0 1 0-14.14"/>`)
	iconTrash   = strokeIcon(`<path d="M3 6h18"/><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6"/><path d="M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/>`)
	iconThumb   = strokeIcon(`<path d="M7 10v12"/><path d="M15 5.88 14 10h5.83a2 2 0 0 1 1.92 2.56l-2.33 8A2 2 0 0 1 17.5 22H4a2 2 0 0 1-2-2v-8a2 2 0 0 1 2-2h2.76a2 2 0 0 0 1.79-1.11L12 2a3.13 3.13 0 0 1 3 3.88Z"/>`)
	iconComment = strokeIcon(`<path d="M7.9 20A9 9 0 1 0 4 16.1L2 22Z"/>`)

	// The heart and the comments with their upper right left open for a
	// count, as NetEase's apps have them: the notch is a circle about
	// (20, 3.6), r 6.6 (countNotch), the same on both. The outlines end in
	// round caps and the filled heart is stroked round, so no edge of the
	// notch is sharp.
	iconHeartNotch     = strokeIcon(`<path d="M13.52 4.66C12.95 5.05 12.44 5.55 12 6.15 10.9 4.65 9.35 3.75 7.55 3.75 4.75 3.75 2.5 5.95 2.5 8.85c0 4.2 4.6 7.85 8.52 11.28.28.25.63.37.98.37s.7-.12.98-.37C16.51 17.04 20.59 13.78 21.37 10.09"/>`)
	iconHeartNotchFill = roundFillIcon(`<path d="M13.52 4.66C12.95 5.05 12.44 5.55 12 6.15 10.9 4.65 9.35 3.75 7.55 3.75 4.75 3.75 2.5 5.95 2.5 8.85c0 4.2 4.6 7.85 8.52 11.28.28.25.63.37.98.37s.7-.12.98-.37C16.51 17.04 20.59 13.78 21.37 10.09A6.6 6.6 0 0 1 13.52 4.66Z"/>`)
	iconCommentNotch   = strokeIcon(`<path d="M13.46 3.12A9 9 0 0 0 4 16.1L2 22l5.9-2A9 9 0 0 0 20.81 10.18"/>`)
	iconPlus           = strokeIcon(`<path d="M12 5v14"/><path d="M5 12h14"/>`)
	iconCheck          = strokeIcon(`<path d="m5 12 4 4L19 6"/>`)
	iconX              = strokeIcon(`<path d="M18 6 6 18"/><path d="m6 6 12 12"/>`)
	iconMore           = fillIcon(`<circle cx="5" cy="12" r="1.9"/><circle cx="12" cy="12" r="1.9"/><circle cx="19" cy="12" r="1.9"/>`)
	iconCopy           = strokeIcon(`<rect x="9" y="9" width="12" height="12" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>`)
	iconLink           = strokeIcon(`<path d="M10 13a5 5 0 0 0 7.5.5l3-3a5 5 0 0 0-7-7l-1.7 1.7"/><path d="M14 11a5 5 0 0 0-7.5-.5l-3 3a5 5 0 0 0 7 7l1.7-1.7"/>`)
	iconShare          = strokeIcon(`<path d="m14 5 7 6.5-7 6.5v-4c-5 0-8.5 1.4-11 5 .6-6 4.2-9.3 11-10z"/>`)
	iconAlbum          = strokeIcon(`<circle cx="12" cy="12" r="9.5"/><circle cx="12" cy="12" r="2.5"/>`)
)

// iconThumbFill is iconThumb filled, its cuff and hand apart as the outline
// draws them.
var iconThumbFill = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor" stroke="currentColor" stroke-width="1.75" stroke-linejoin="round"><path d="M2.9 10.9h2.3v10.2H2.9z"/><path d="M9 10.4 12 2a3.13 3.13 0 0 1 3 3.88L14 10h5.83a2 2 0 0 1 1.92 2.56l-2.33 8A2 2 0 0 1 17.5 22H9z"/></svg>`))

var (
	iconReload   = strokeIcon(`<path d="M20 7v5h-5"/><path d="M20 12a8 8 0 1 0-2.3 5.7"/>`)
	iconUpDown   = strokeIcon(`<path d="m7 15 5 5 5-5"/><path d="m7 9 5-5 5 5"/>`)
	iconSettings = strokeIcon(`<path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z"/><circle cx="12" cy="12" r="3"/>`)
	iconPin      = strokeIcon(`<path d="M12 17v5"/><path d="M9 10.76a2 2 0 0 1-1.11 1.79l-1.78.9A2 2 0 0 0 5 15.24V16a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1v-.76a2 2 0 0 0-1.11-1.79l-1.78-.9A2 2 0 0 1 15 10.76V7a1 1 0 0 1 1-1 2 2 0 0 0 0-4H8a2 2 0 0 0 0 4 1 1 0 0 1 1 1z"/>`)
	iconInfo     = strokeIcon(`<circle cx="12" cy="12" r="9"/><path d="M12 11v6"/><path d="M12 7h.01"/>`)
	iconSignOut  = strokeIcon(`<path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/><path d="m16 17 5-5-5-5"/><path d="M21 12H9"/>`)
)
