package app

import (
	"errors"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/player"
)

// outputList is the system's audio outputs as last listed, for the
// settings: listed again when they show after a while, as devices come
// and go.
type outputList struct {
	outs []audio.Output
	at   time.Time
}

// outputs lists the outputs, at most once every few seconds.
func (a *app) outputs() []audio.Output {
	if time.Since(a.outputList.at) > 3*time.Second {
		a.outputList.outs, _ = audio.Outputs()
		a.outputList.at = time.Now()
	}
	return a.outputList.outs
}

// applyOutput plays through the output the listener chose, alone where
// they asked for it.
func (a *app) applyOutput() {
	audio.SetOutput(a.settings.OutputDevice)
	audio.SetExclusive(a.settings.Exclusive && exclusiveOffered)
}

// exclusiveOffered is whether the output can have its device to itself:
// on Windows, WASAPI's exclusive mode.
const exclusiveOffered = runtime.GOOS == "windows"

// exclusiveRow lets the listener have music play through the output alone,
// at each track's rate. On, it says what the device plays at, or, where it
// could not have it, why it plays shared.
func (a *app) exclusiveRow(k *settingsKit) {
	if !exclusiveOffered {
		return
	}
	s := &a.settings
	r := settingRow{label: "独占模式", desc: "Cloudy 单独占用输出设备，按每首歌的采样率原样送给声卡，不经过系统混音。音量 100%、关掉音效和音量均衡时，声卡收到的和文件里的一模一样。开启时其他程序没有声音，系统音量合成器调不了 Cloudy 的音量；暂停后立即让出设备，停止播放几秒后也会让出"}
	if s.Exclusive {
		if f, open := audio.OutputFormat(); open {
			switch {
			case f.Exclusive:
				r.desc, r.keep = "独占 · "+formatLabel(f)+" · "+pathNote(f, signalPath{
					trackRate: a.pl.SampleRate(), volume: a.volume, speed: a.pl.Speed(),
					normalize: s.Normalize, effects: s.Effects.On,
				}), true
			case f.Shared != nil:
				r.desc, r.warn = sharedReason(f.Shared), true
			}
		}
	}
	k.rowOf(r, func() {
		k.toggle("exclusive", "独占模式", &s.Exclusive, false, a.applyOutput)
	})
}

// signalPath is what stands between the track as decoded and the output.
type signalPath struct {
	trackRate          int // 0 while none is loaded
	volume, speed      float64
	normalize, effects bool
}

// pathNote says whether the device gets the track sample for sample, as
// 原样输出, or what changes it.
func pathNote(f audio.Format, p signalPath) string {
	var why []string
	if p.trackRate > 0 && p.trackRate != f.Rate {
		why = append(why, "声卡不支持 "+strconv.FormatFloat(float64(p.trackRate)/1000, 'f', -1, 64)+" kHz，已重采样")
	}
	if p.volume < player.FullVolume {
		why = append(why, "音量不是 100%")
	}
	if p.effects {
		why = append(why, "音效开着")
	}
	if p.normalize {
		why = append(why, "音量均衡开着")
	}
	if p.speed != 0 && p.speed != 1 {
		why = append(why, "变速播放")
	}
	if len(why) == 0 {
		return "原样输出"
	}
	return strings.Join(why, "、") + "，不是原样输出"
}

// formatLabel says what a device plays at, as 96 kHz · 24 bit.
func formatLabel(f audio.Format) string {
	rate := strconv.FormatFloat(float64(f.Rate)/1000, 'f', -1, 64) + " kHz"
	bits := strconv.Itoa(f.Bits) + " bit"
	if f.Float {
		bits += " 浮点"
	}
	return rate + " · " + bits
}

// sharedReason says why the output plays shared although it was asked to
// have its device to itself.
func sharedReason(err error) string {
	switch {
	case errors.Is(err, audio.ErrDeviceInUse):
		return "其他程序正在独占这个设备，现在按共享模式播放"
	case errors.Is(err, audio.ErrExclusiveNotAllowed):
		return "这个设备不允许独占（在系统声音设置的设备属性里可以打开），现在按共享模式播放"
	case errors.Is(err, audio.ErrNoExclusiveFormat):
		return "这个设备不支持独占（蓝牙耳机通常不支持），现在按共享模式播放"
	}
	return "无法独占这个设备，现在按共享模式播放"
}

// outputRow lets the listener choose the output music plays through, where
// the system lists them.
func (a *app) outputRow(c *ui.Context, row func(string, string, func())) {
	outs := a.outputs()
	if len(outs) == 0 {
		return
	}
	const follow = "跟随系统默认"
	labels := []string{follow}
	chosen := follow
	desc := "耳机和音箱来回切换时，可以固定从其中一个播放"
	found := a.settings.OutputDevice == ""
	for _, o := range outs {
		label := o.Name
		if o.Default {
			label += "（默认）"
		}
		labels = append(labels, label)
		if o.ID == a.settings.OutputDevice {
			chosen, found = label, true
		}
	}
	if !found {
		desc = "所选设备现在不可用，暂时从系统默认设备播放"
	}
	row("输出设备", desc, func() {
		if a.valueSelect(c.Key("output-device"), "输出设备", &chosen, labels) {
			a.settings.OutputDevice = ""
			for i, o := range outs {
				if labels[i+1] == chosen {
					a.settings.OutputDevice = o.ID
				}
			}
			a.applyOutput()
			a.changed()
		}
	})
}
