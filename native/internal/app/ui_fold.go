package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

// foldButton is 展开全部 n at the right of a section's title, which unfolds
// what the section holds past what it shows (foldGrid), and 收起 once open.
// It reports a click. 我的音乐, 私人雷达 and 今日为你推荐 have it.
func (a *app) foldButton(c *ui.Context, open bool, n int) bool {
	p := a.pal
	label := fmt.Sprintf("展开全部 %d", n)
	if open {
		label = "收起"
	}
	b := ui.ButtonBase(c.Key("fold")).Height(28).PaddingX(12).Gap(6).Radius(999).AlignItems(ui.Center).FocusRing(false).
		Role(ui.RoleDisclosure).Label(label)
	b.Expanded(open)
	bg := p.hover
	if b.Hovered() {
		bg = p.press
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 100 * time.Millisecond}))
	b.Children(func() {
		ui.Text(c, label).FontSize(12.5).SingleLine()
		turn := float32(0)
		if open {
			turn = 180
		}
		ui.Icon(c, iconDown).Size(12, 12).TextColor(p.muted).Rotate(b.AnimateTo("turn", turn, motionFast))
	})
	return b.Clicked()
}
