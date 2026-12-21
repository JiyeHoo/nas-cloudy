package app

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The pictures kept for the main window's background (#222): a gallery of
// them, in a pane that grows out of 设置 → 外观 → 自定义背景, each shown as
// the window would look over it, to choose one, add another or delete one.

// pageImageItem is a picture kept for the background: the copy in the
// app's data, and what the listener's file was called.
type pageImageItem struct {
	Path  string `json:"path"`
	Label string `json:"label,omitempty"`
}

// pageGallery is the gallery's state: open, the picture asked to be
// deleted and when (a second click deletes it), and the pictures' small
// copies for its previews, by path.
type pageGallery struct {
	open     bool
	shutAt   time.Time // when a press outside it closed it
	deleting string
	deleteAt time.Time
	leave    *pageLeave // the picture on its way out, or back in
	undo     *pageUndo  // the picture last deleted, which may be put back
	cellH    float32    // how far down a row of cards the next one is
	cols     int        // how many cards a row has
	// gpuAt is when the gallery last painted on the GPU, which a card
	// burns on: on the CPU it fades, as in Lite. A paint off screen, on the
	// CPU, as a capture of the window hidden, leaves it.
	gpuAt     time.Time
	thumbs    map[string]*pageThumb
	thumbBusy map[string]bool
}

// pageThumb is a picture of the gallery small, as it is and blurred.
type pageThumb struct {
	sharp, soft *ui.Bitmap
	w, h        float32
	failed      bool
}

// pageThumbLong is how many pixels across a picture's preview keeps.
const pageThumbLong = 480

// pageShutFor is how soon after a press outside closed the gallery a
// click on what opens it is the end of that press, not one to open it.
const pageShutFor = 500 * time.Millisecond

// pageDeleteFor is how long the second click that deletes a picture may
// come after the first.
const pageDeleteFor = 3 * time.Second

// pageImages are the pictures kept, the one chosen among them: one chosen
// before there was a gallery is kept in it.
func (a *app) pageImages() []pageImageItem {
	s := &a.settings
	if s.PageImage != "" && !slices.ContainsFunc(s.PageImages, func(it pageImageItem) bool { return it.Path == s.PageImage }) {
		s.PageImages = append(s.PageImages, pageImageItem{Path: s.PageImage, Label: s.PageImageLabel})
	}
	return s.PageImages
}

// pageThumbOf is the preview of the picture at path, loaded off the main
// thread the first time it is asked for: nil until it is.
func (a *app) pageThumbOf(path string) *pageThumb {
	g := &a.pageGallery
	if t := g.thumbs[path]; t != nil {
		return t
	}
	if g.thumbBusy[path] || a.win == nil {
		return nil
	}
	if g.thumbBusy == nil {
		g.thumbBusy, g.thumbs = map[string]bool{}, map[string]*pageThumb{}
	}
	g.thumbBusy[path] = true
	go func() {
		t := readPageThumb(path)
		a.post(func() {
			delete(g.thumbBusy, path)
			g.thumbs[path] = t
		})
	}()
	return nil
}

// readPageThumb reads the picture at path small, as it is and blurred.
func readPageThumb(path string) *pageThumb {
	b, err := os.ReadFile(path)
	if err != nil {
		return &pageThumb{failed: true}
	}
	img, err := decodeImage(b)
	if err != nil {
		return &pageThumb{failed: true}
	}
	small := fitImage(img, pageThumbLong)
	r := small.Bounds()
	return &pageThumb{sharp: ui.NewBitmap(small), soft: ui.NewBitmap(blurPageImage(small)), w: float32(r.Dx()), h: float32(r.Dy())}
}

// pickPageImage asks for pictures for the main window's background, keeps
// a copy of each in the app's data and the gallery, and chooses the first.
func (a *app) pickPageImage() {
	win := a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: "添加背景图片", Multiple: true,
			Filters: []mygo.FileFilter{{Name: "图片", Extensions: []string{"png", "jpg", "jpeg", "webp", "bmp", "gif"}}}})
		if err != nil || len(paths) == 0 {
			return
		}
		var kept []pageImageItem
		failed := false
		for _, p := range paths {
			to, err := keepPageImage(p)
			if err != nil {
				failed = true
				continue
			}
			kept = append(kept, pageImageItem{Path: to, Label: filepath.Base(p)})
		}
		a.post(func() { a.addPageImages(kept, failed) })
	}()
}

// addPageImages keeps pictures in the gallery, and chooses the first.
func (a *app) addPageImages(kept []pageImageItem, failed bool) {
	if failed {
		a.toast = "有图片读取失败，请换一张"
	}
	if len(kept) == 0 {
		return
	}
	a.pageImages()
	a.settings.PageImages = append(a.settings.PageImages, kept...)
	a.choosePageImage(kept[0].Path)
}

// choosePageImage makes the kept picture at path the background, or none
// if "".
func (a *app) choosePageImage(path string) {
	s := &a.settings
	// The picture there was fades out as none is chosen.
	a.pageImgOut = pageImageState{}
	if path == "" && s.PageImage != "" && a.pageImg.bmp != nil && a.pageImg.path == s.PageImage {
		a.pageImgOut = a.pageImg
	}
	s.PageImage, s.PageImageLabel = path, ""
	for _, it := range a.pageImages() {
		if it.Path == path {
			s.PageImageLabel = it.Label
		}
	}
	a.pageImg = pageImageState{}
	a.loadPageImage()
	a.changed()
}

// setPageImage makes path the background picture, or none if "".
func (a *app) setPageImage(path string) { a.choosePageImage(path) }

// deletePageImage takes the picture at path out of the gallery and deletes
// its copy; the background it was is none then.
func (a *app) deletePageImage(path string) {
	s := &a.settings
	list := a.pageImages()
	s.PageImages = slices.DeleteFunc(slices.Clone(list), func(it pageImageItem) bool { return it.Path == path })
	if s.PageImage == path {
		a.choosePageImage("")
	} else {
		a.changed()
	}
	if isKeptPageImage(path) {
		os.Remove(path) // at once: 撤销删除 may write it back
	}
}

// isKeptPageImage says path is a copy the app keeps, which it may delete,
// not a picture of the listener's own.
func isKeptPageImage(path string) bool {
	return strings.HasPrefix(filepath.Base(path), pageImageName+"-")
}

// keepPageImage copies the picture at from into the app's data, under a
// name of its own.
func keepPageImage(from string) (string, error) {
	b, err := os.ReadFile(from)
	if err != nil {
		return "", err
	}
	if _, err := decodeImage(b); err != nil {
		return "", err
	}
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	ext := strings.ToLower(filepath.Ext(from))
	to := filepath.Join(dir, pageImageName+"-"+strconv.FormatInt(time.Now().UnixNano(), 36)+ext)
	if err := os.WriteFile(to, b, 0o644); err != nil {
		return "", err
	}
	return to, nil
}

// pageImageRows are the background's settings: 自定义背景, which opens the
// gallery, saying the picture chosen; chosen, how much of it shows, and
// whether it is soft.
func (a *app) pageImageRows(k *settingsKit) {
	c, s := k.c, &a.settings
	g := &a.pageGallery
	value := "未使用"
	if s.PageImage != "" {
		value = s.PageImageLabel
		if value == "" {
			value = "已设置"
		}
	}
	o := &rowOpens{key: "page-gallery", name: "自定义背景", open: g.open}
	o.toggle = func() {
		switch {
		case g.open:
			g.open = false
			a.growShut("page-gallery")
		case c.Now().Sub(g.shutAt) < pageShutFor:
			// The press that closed it, outside it, on this row: the
			// click it ends in does not open it again.
		default:
			a.growFromRect("page-gallery", o.at, 14)
			g.open = true
		}
	}
	k.rowOf(settingRow{label: "自定义背景", desc: "用自己的图片作为主界面的背景，铺在侧栏和页面后面；播放页仍用封面", opens: o}, func() {
		bg := ui.Color{}
		if o.hovered {
			bg = k.ink.hover
		}
		ui.Row(c.Key("page-gallery-value")).Gap(4).AlignItems(ui.Center).Children(func() {
			ui.Text(c, value).FontSize(13).TextColor(k.ink.muted).SingleLine().MaxWidth(180)
			chevron := ui.Box(c.Key("page-gallery-chevron")).Size(30, 30).Radius(999).Center().Shrink(0)
			chevron.Background(chevron.AnimateColor("bg", bg, motionHover))
			chevron.Children(func() {
				ui.Icon(c, iconForward).Size(13, 13).TextColor(k.ink.muted)
			})
		})
	})
	a.pageGalleryPane(c, o.at)
	on := s.PageImage != ""
	k.sub("图片显示程度", "越高图片越清楚，越低文字越好认", on, func() {
		v := float64(s.pageImageShowOf())
		a.settingSlider(c.Key("page-image-show"), "图片显示程度", &v, on, k.ink)
		v = max(pageImageShowMin, min(v, pageImageShowMax))
		if float32(v) != s.pageImageShowOf() {
			s.PageImageShow = v
		}
	})
	k.sub("模糊图片", "", on, func() {
		k.toggle("page-image-blur", "模糊背景图片", &s.PageImageBlur, !on, nil)
	})
}

// pageGalleryW is how wide the gallery is, and pageCardW one of its cards.
const (
	pageGalleryW = 600
	pageCardW    = 172
	pageCardH    = pageCardW * 10 / 16
)

// pageGalleryPane is the gallery, grown out of the row that opens it, from:
// 不使用, then the pictures kept, each as the window would look over it,
// the one chosen ringed, then 添加图片.
func (a *app) pageGalleryPane(c *ui.Context, from ui.Rect) {
	g := &a.pageGallery
	// A picture on its way ends with its motion, or as the gallery shuts,
	// which takes 撤销删除 with it.
	a.settlePageLeave(c.Now(), !g.open)
	if u := g.undo; u != nil && (!g.open || c.Now().Sub(u.at) >= pageUndoFor) {
		a.settlePageUndo()
	}
	k := a.growK(c, "page-gallery", g.open, growOpen)
	if !g.open && k <= growGone {
		return
	}
	if g.leave != nil {
		c.AnimationFrame()
	}
	ink := a.inkOn(false)
	ww, wh := c.Size()
	w := min(float32(pageGalleryW), ww-48)
	h := a.growEasedH(c, "page-gallery")
	if h <= 0 {
		h = 420
	}
	full := ui.Rect{X: (ww - w) / 2, Y: max(24, (wh-h)/2), W: w}
	ui.Overlay(c, func() {
		spec := growSpec{key: "page-gallery", k: k, open: g.open, from: from, fromRadius: 14, full: full, guess: h, radius: 26, easeH: true}
		shape, _ := a.growPane(c, spec, func(panel ui.Element) {
			// Solid, not glass: it opens over the settings, a pane of their
			// own, and a light glass over another let their rows read
			// through it.
			panel.Radius(26).Background(a.pal.bg).Padding(14, 16, 18, 16).Gap(12).TextColor(ink.text).Label("自定义背景")
			panel.Children(func() {
				ui.Row(c).Height(32).AlignItems(ui.Center).PaddingX(4).Children(func() {
					ui.Text(c, "自定义背景").FontSize(17).FontWeight(700).LetterSpacing(-0.2).Grow(1)
					// The picture last deleted can be put back for a while.
					undo := ui.Box(c.Key("page-undo-room"))
					offered := undo.AnimateTo("in", b2f(g.undo != nil), motionFast)
					if g.undo != nil {
						c.After(time.Until(g.undo.at.Add(pageUndoFor)))
					}
					if offered > 0.01 {
						undo.Opacity(offered).Margin(0, 4, 0, 0).Children(func() {
							b := settingAction(c.Key("page-undo"), ink, a.pal.accent, "撤销删除", nil, g.undo == nil, false)
							if b.Clicked() {
								a.undoPageDelete(c.Now())
							}
						})
					}
					if iconButton(c.Key("page-gallery-close"), iconX, 12, ink.muted, "关闭").Size(28, 28).Clicked() {
						g.open = false
						a.growShut("page-gallery")
					}
				})
				items := a.pageImages()
				cols := max(1, int((w-32-8+14)/(pageCardW+14)))
				ui.Scroll(c.Key("page-gallery-cards")).MaxHeight(min(wh-160, 3*(pageCardH+46))).Children(func() {
					// Room about the cards for the ring of the one chosen, and
					// their shadow, which the scroll would cut.
					// The cards after one on its way slide up a place into
					// its, or, after one coming back, down out of it.
					lead, slide := -1, float32(0)
					if l := g.leave; l != nil {
						if i := slices.IndexFunc(items, func(it pageImageItem) bool { return it.Path == l.item.Path }); i >= 0 {
							lead, slide = i+1, l.look(a.motion, c.Now()).slide
						}
					}
					place := 0
					shift := func() (dx, dy float32, j int) {
						j = place
						place++
						if lead >= 0 && j > lead {
							dx, dy = a.pageSlotShift(j, cols, slide)
						}
						return dx, dy, j
					}
					g.cols = cols
					ui.Grid(c.Key("page-gallery-grid")).Columns(cols).GapX(14).GapY(14).Padding(4).Children(func() {
						if col := a.pageCard(c, pageImageItem{}, ink, shift); col.LayoutBounds().H > 0 {
							g.cellH = col.LayoutBounds().H + 14
						}
						for _, it := range items {
							a.pageCard(c, it, ink, shift)
						}
						a.pageAddCard(c, ink, shift)
					})
				})
			})
		})
		if g.open && (shape.PressedOutside() || shape.OverlayShortcut(0, ui.KeyEscape)) {
			g.open, g.shutAt = false, c.Now()
			a.growShut("page-gallery")
		}
	})
}

// pageCard is a card of the gallery: it, as the window would look over it
// (none for 不使用), its name under it, ringed if chosen; under the pointer
// it rises a little and offers to delete it, which a second click does.
// shift says how far it stands from its place, as the cards about one on
// its way slide (pageSlotShift); it returns the card's column.
func (a *app) pageCard(c *ui.Context, it pageImageItem, ink paneInk, shift func() (float32, float32, int)) ui.Element {
	s, g := &a.settings, &a.pageGallery
	chosen := s.PageImage == it.Path
	label := it.Label
	if it.Path == "" {
		label = "不使用"
	}
	var thumb *pageThumb
	if it.Path != "" {
		thumb = a.pageThumbOf(it.Path)
	}
	look, leaving := a.pageLeaving(it, c.Now())
	col := ui.Column(c.Key("page-card-" + it.Path)).Gap(8)
	dx, dy, j := shift()
	// Near a card burning, lit on the side facing it, leaning away.
	heat, fire := a.pageBurnLight(j, g.cols, c.Now())
	if heat > 0.005 {
		ax, ay := pageCardW/2-fire.X, pageCardH/2-fire.Y
		if n := float32(math.Hypot(float64(ax), float64(ay))); n > 0 {
			lean := 3 * heat / 0.42
			dx, dy = dx+ax/n*lean, dy+ay/n*lean
		}
		k := 1 - 0.006*heat/0.42
		col.Scale(k, k)
	}
	if dx != 0 || dy != 0 {
		col.Translate(dx, dy)
	}
	col.Children(func() {
		card := ui.ButtonBase(c.Key("card")).Size(pageCardW, pageCardH).Radius(14).FocusRing(false).
			Role(ui.RoleRadio).Checked(chosen).Label("背景：" + label)
		hot := card.Hovered() && !leaving
		lift := card.AnimateTo("lift", b2f(hot && !card.Pressed()), motionFast)
		press := ui.Pose{}
		if card.Pressed() && !leaving {
			press.Scale = 0.97
		}
		card.AnimatePose(press, ui.Snappy)
		ring := card.AnimateTo("ring", b2f(chosen), motionFast)
		if leaving {
			a.pageLeaveCard(card, look)
		}
		accent := a.pal.accent
		dark, bg, text := a.pal.dark, a.pal.bg, a.pal.text
		show, soft := s.pageImageShowOf(), s.PageImageBlur
		card.Draw(func(p *ui.Painter, r ui.Rect) {
			if p.Accelerated() {
				g.gpuAt = p.Now()
			}
			if lift > 0.01 {
				p.Shadow(r, 14, 0, 4+6*lift, 10+12*lift, -4, ui.RGBA(0, 0, 0, 0.14+0.14*lift))
			}
			p.Clip(r, 14, func() {
				drawPagePreview(p, r, thumb, show, soft, dark, bg, text)
			})
			drawBurnLight(p, r, heat, fire, dark)
			p.Stroke(r, text.Alpha(0.08), 14, 1)
			if ring > 0.01 {
				o := ui.Rect{X: r.X - 3, Y: r.Y - 3, W: r.W + 6, H: r.H + 6}
				p.Stroke(o, accent.Alpha(ring), 17, 2)
			}
		})
		card.Children(func() {
			if chosen {
				ui.Box(c.Key("check")).Absolute().Right(8).Top(8).Size(20, 20).Radius(999).Center().Background(accent).
					PassThrough().Children(func() { ui.Icon(c, iconCheck).Size(11, 11).TextColor(a.pal.onAccent) })
			}
			if it.Path != "" && !leaving && (hot || g.deleting == it.Path) {
				a.pageDeleteButton(c, it)
			}
			// Burning, its 删除 burns first, with the card.
			if leaving && look.burning {
				ui.Box(c.Key("delete")).Absolute().Left(8).Top(8).Height(24).Width(max(g.leave.dotW, 24)).Radius(999).Center().
					PassThrough().Background(dangerColor).Children(func() {
					ui.Text(c, "删除").FontSize(12).FontWeight(600).TextColor(white).SingleLine()
				})
			}
			if thumb != nil && thumb.failed {
				ui.Box(c).Absolute().Left(0).Right(0).Top(0).Bottom(0).Center().PassThrough().Children(func() {
					ui.Text(c, "读取失败").FontSize(12).TextColor(ink.muted)
				})
			}
		})
		if card.Clicked() && !chosen && !leaving {
			a.choosePageImage(it.Path)
		}
		weight := 500
		if chosen {
			weight = 600
		}
		name := ui.Text(c, label).FontSize(12.5).FontWeight(weight).TextColor(ink.text.Alpha(0.86)).SingleLine().MaxWidth(pageCardW).TextAlign(ui.Center).Width(pageCardW)
		if leaving {
			name.Opacity(1 - look.name)
			// Its sparks, over it, not burnt with it.
			a.pageBurnSparks(c, look)
		}
	})
	return col
}

// pageDeleteButton deletes the picture it of the gallery: once clicked it
// says 删除 in red, and a second click in pageDeleteFor deletes it.
func (a *app) pageDeleteButton(c *ui.Context, it pageImageItem) {
	g := &a.pageGallery
	asking := g.deleting == it.Path && time.Since(g.deleteAt) < pageDeleteFor
	if g.deleting == it.Path && !asking {
		g.deleting = ""
	}
	b := ui.ButtonBase(c.Key("delete")).Absolute().Left(8).Top(8).Height(24).Radius(999).Center().FocusRing(false)
	fill := ui.RGBA(20, 20, 24, 0.62)
	if asking {
		fill = dangerColor
		b.PaddingX(10).Label("确认删除 " + it.Label)
		c.After(time.Until(g.deleteAt.Add(pageDeleteFor)))
	} else {
		b.Width(24).Label("删除 " + it.Label)
	}
	if b.Hovered() && !asking {
		fill = ui.RGBA(20, 20, 24, 0.8)
	}
	b.Background(b.AnimateColor("bg", fill, motionHover)).Children(func() {
		if asking {
			ui.Text(c, "删除").FontSize(12).FontWeight(600).TextColor(white)
		} else {
			ui.Icon(c, iconX).Size(10, 10).TextColor(white)
		}
	})
	if b.Clicked() {
		if asking {
			g.deleting = ""
			a.startPageDelete(it, b.LayoutBounds().W, c.Now())
			return
		}
		g.deleting, g.deleteAt = it.Path, time.Now()
	}
}

// pageAddCard adds pictures to the gallery.
func (a *app) pageAddCard(c *ui.Context, ink paneInk, shift func() (float32, float32, int)) {
	col := ui.Column(c.Key("page-card-add")).Gap(8)
	if dx, dy, _ := shift(); dx != 0 || dy != 0 {
		col.Translate(dx, dy)
	}
	col.Children(func() {
		card := ui.ButtonBase(c.Key("card")).Size(pageCardW, pageCardH).Radius(14).FocusRing(false).Center().Label("添加图片")
		fill := ink.hover.Alpha(0)
		if card.Hovered() {
			fill = ink.hover
		}
		press := ui.Pose{}
		if card.Pressed() {
			press.Scale = 0.97
		}
		card.AnimatePose(press, ui.Snappy)
		line := ink.faint
		card.Background(card.AnimateColor("bg", fill, motionHover)).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Stroke(r, line, 14, 1)
		}).Children(func() {
			ui.Icon(c, iconPlus).Size(20, 20).TextColor(ink.muted)
		})
		if card.Clicked() {
			a.pickPageImage()
		}
		ui.Text(c, "添加图片").FontSize(12.5).TextColor(ink.muted).Width(pageCardW).TextAlign(ui.Center)
	})
}

// drawPagePreview draws, in r, the window as it would look over the picture
// of thumb (none, plain), shown show of the way, soft or sharp: its
// sidebar, a page of cards, the bar floating at its foot.
func drawPagePreview(p *ui.Painter, r ui.Rect, thumb *pageThumb, show float32, soft, dark bool, bg, text ui.Color) {
	p.Fill(r, bg, 0)
	if thumb != nil && !thumb.failed {
		bmp := thumb.sharp
		if soft {
			bmp = thumb.soft
		}
		p.ImageRegion(bmp, ui.Rect{}, coverRect(r, thumb.w, thumb.h), ui.ImageOptions{Tint: white.Alpha(show)})
		p.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H / 3}, ui.LinearGradient{Angle: 180, From: bg.Alpha(0.35), To: bg.Alpha(0)}, 0)
		p.FillGradient(ui.Rect{X: r.X, Y: r.Y + r.H*2/3, W: r.W, H: r.H / 3}, ui.LinearGradient{Angle: 180, From: bg.Alpha(0), To: bg.Alpha(0.4)}, 0)
	}
	// The sidebar, under a heavier veil, and its rows.
	sw := r.W * 0.27
	if thumb != nil && !thumb.failed {
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: sw, H: r.H}, bg.Alpha(0.34), 0)
	} else {
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: sw, H: r.H}, text.Alpha(0.04), 0)
	}
	ink := text.Alpha(0.28)
	if dark {
		ink = text.Alpha(0.34)
	}
	for i := range 5 {
		p.Fill(ui.Rect{X: r.X + 8, Y: r.Y + 12 + float32(i)*11, W: sw - 18 - float32(i%3)*6, H: 4}, ink, 2)
	}
	// A page: its title, and a row of cards.
	px := r.X + sw + 10
	p.Fill(ui.Rect{X: px, Y: r.Y + 12, W: r.W * 0.28, H: 7}, text.Alpha(0.5), 3.5)
	cw := (r.X + r.W - 10 - px - 12) / 3
	for i := range 3 {
		p.Fill(ui.Rect{X: px + float32(i)*(cw+6), Y: r.Y + 28, W: cw, H: cw}, text.Alpha(0.1), 5)
	}
	// The bar, floating.
	bar := ui.Rect{X: px - 4, Y: r.Y + r.H - 20, W: r.X + r.W - 6 - (px - 4), H: 12}
	p.Fill(bar, bg.Alpha(0.82), 6)
	p.Stroke(bar, text.Alpha(0.08), 6, 0.5)
}
