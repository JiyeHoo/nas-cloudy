package app

import (
	"runtime"

	"github.com/egoist/mygo/ui"
)

// The navigation drawer also works for tablets. Phone pages need narrower
// gutters and stacked headers so artwork never takes space from the controls.
func phoneBrowser(c *ui.Context) bool {
	w, _ := c.Size()
	return runtime.GOOS == "js" && w < 600
}

func pagePadding(c *ui.Context) float32 {
	if phoneBrowser(c) {
		return 16
	}
	return pagePad
}

// List rows have their own horizontal padding. Their headers share the
// scroll container and still need a readable margin on a phone.
func listPagePadding(c *ui.Context) float32 {
	if phoneBrowser(c) {
		return 12
	}
	return pagePad - 12
}

func listHeaderLayout(c *ui.Context) ui.Element {
	if phoneBrowser(c) {
		return ui.Column(c).Gap(14).AlignItems(ui.Stretch)
	}
	return ui.Row(c).Gap(28).AlignItems(ui.End)
}

func headerArtworkSize(c *ui.Context) float32 {
	if phoneBrowser(c) {
		return 112
	}
	return 212
}
