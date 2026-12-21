package player

import (
	"bytes"
	"encoding/binary"
	"sort"
)

// A seekPoint pairs a fraction of a song's playing time with the byte its
// frame starts at.
type seekPoint struct {
	at  float64
	off int64
}

// vbrTOC reads the table of contents a variable bit rate MP3 keeps in its
// first frame, a Xing (LAME) or VBRI header, as points from the song's start
// to its end. It returns nil for a file without one, whose bit rate is taken
// as constant: the "Info" header LAME writes into constant bit rate files
// is skipped for that reason, as bytes already map to time there.
func vbrTOC(dl *download, start int64) []seekPoint {
	if !dl.waitAt(start, 4) {
		return nil
	}
	off := findFrame(dl, start)
	if !dl.waitAt(off, 4) {
		return nil
	}
	size := frameSize(dl.peek(off, 4))
	if size <= 0 {
		return nil
	}
	dl.waitAt(off, int64(size))
	frame := dl.peek(off, size)
	if len(frame) < size {
		return nil
	}
	total := dl.totalSize()
	if i := bytes.Index(frame[4:min(len(frame), 48)], []byte("Xing")); i >= 0 {
		return xingTOC(frame[4+i:], off, total)
	}
	if len(frame) >= 36+26 && string(frame[36:40]) == "VBRI" {
		return vbriTOC(frame[36:], off)
	}
	return nil
}

// xingTOC reads a Xing header: flags, then the frame count, the byte count
// and a hundred entries, each the byte at that percent of the playing time
// in 256ths of the byte count.
func xingTOC(h []byte, base, total int64) []seekPoint {
	if len(h) < 8 {
		return nil
	}
	flags := binary.BigEndian.Uint32(h[4:])
	p := 8
	if flags&1 != 0 {
		p += 4
	}
	length := total - base
	if flags&2 != 0 {
		if len(h) < p+4 {
			return nil
		}
		if n := int64(binary.BigEndian.Uint32(h[p:])); n > 0 {
			length = n
		}
		p += 4
	}
	if flags&4 == 0 || len(h) < p+100 || length <= 0 {
		return nil
	}
	toc := make([]seekPoint, 0, 101)
	for i := range 100 {
		toc = append(toc, seekPoint{float64(i) / 100, base + int64(h[p+i])*length/256})
	}
	return append(toc, seekPoint{1, base + length})
}

// vbriTOC reads a Fraunhofer VBRI header: the frame count, then entries of
// how many bytes each run of frames takes.
func vbriTOC(h []byte, base int64) []seekPoint {
	frames := int64(binary.BigEndian.Uint32(h[14:]))
	entries := int(binary.BigEndian.Uint16(h[18:]))
	scale := int64(binary.BigEndian.Uint16(h[20:]))
	width := int(binary.BigEndian.Uint16(h[22:]))
	per := int64(binary.BigEndian.Uint16(h[24:]))
	if frames <= 0 || entries <= 0 || width < 1 || width > 4 || len(h) < 26+entries*width {
		return nil
	}
	toc := make([]seekPoint, 0, entries+1)
	toc = append(toc, seekPoint{0, base})
	off := base
	for i := range entries {
		var n int64
		for _, b := range h[26+i*width : 26+(i+1)*width] {
			n = n<<8 | int64(b)
		}
		off += n * scale
		at := float64(int64(i+1)*per) / float64(frames)
		if at > 1 {
			break
		}
		toc = append(toc, seekPoint{at, off})
	}
	return toc
}

// tocOffset finds the byte at a fraction of the playing time, between the
// two points around it.
func tocOffset(toc []seekPoint, at float64) int64 {
	i := sort.Search(len(toc), func(i int) bool { return toc[i].at > at })
	if i == 0 {
		return toc[0].off
	}
	if i == len(toc) {
		return toc[len(toc)-1].off
	}
	a, b := toc[i-1], toc[i]
	return a.off + int64(float64(b.off-a.off)*(at-a.at)/(b.at-a.at))
}
