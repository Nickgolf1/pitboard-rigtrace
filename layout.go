package main

import (
	"encoding/binary"
	"math"
	"strings"
	"unicode/utf8"
)

// layout computes C struct offsets from a field list, so no offset is typed by hand.
type layout struct {
	pack, off, align int
	at               map[string]int
}

func newLayout(pack int) *layout { return &layout{pack: pack, align: 1, at: map[string]int{}} }

// add appends fields of the same type. count is the array length.
func (l *layout) add(size, align, count int, names ...string) *layout {
	if align > l.pack {
		align = l.pack
	}
	if align > l.align {
		l.align = align
	}
	for _, n := range names {
		l.off = (l.off + align - 1) / align * align
		l.at[n] = l.off
		l.off += size * count
	}
	return l
}
func (l *layout) f64(n ...string) *layout          { return l.add(8, 8, 1, n...) }
func (l *layout) f32(n ...string) *layout          { return l.add(4, 4, 1, n...) }
func (l *layout) i32(n ...string) *layout          { return l.add(4, 4, 1, n...) }
func (l *layout) i16(n ...string) *layout          { return l.add(2, 2, 1, n...) }
func (l *layout) u64(n ...string) *layout          { return l.add(8, 8, 1, n...) }
func (l *layout) b(n ...string) *layout            { return l.add(1, 1, 1, n...) }
func (l *layout) bytes(c int, n ...string) *layout { return l.add(1, 1, c, n...) }
func (l *layout) vec(n ...string) *layout          { return l.add(8, 8, 3, n...) }
func (l *layout) size() int                        { return (l.off + l.align - 1) / l.align * l.align }

// view reads typed values out of a snapshot, returning zero when out of range.
type view struct {
	b    []byte
	base int
	l    *layout
}

func (v view) o(n string) int {
	o, ok := v.l.at[n]
	if !ok {
		panic("unknown field " + n)
	}
	return v.base + o
}
func (v view) f64(n string, i int) float64 { return rdF64(v.b, v.o(n)+8*i) }
func (v view) f32(n string, i int) float64 { return rdF32(v.b, v.o(n)+4*i) }
func (v view) i32(n string) int            { return rdI32(v.b, v.o(n)) }
func (v view) i16(n string) int            { return int(int16(rdU16(v.b, v.o(n)))) }
func (v view) u8(n string, i int) int      { return rdU8(v.b, v.o(n)+i) }
func (v view) str(n string, max int) string {
	return rdStr(v.b, v.o(n), max)
}

func rdU8(b []byte, o int) int {
	if o < 0 || o >= len(b) {
		return 0
	}
	return int(b[o])
}
func rdU16(b []byte, o int) uint16 {
	if o < 0 || o+2 > len(b) {
		return 0
	}
	return binary.LittleEndian.Uint16(b[o:])
}
func rdU32(b []byte, o int) uint32 {
	if o < 0 || o+4 > len(b) {
		return 0
	}
	return binary.LittleEndian.Uint32(b[o:])
}
func rdI32(b []byte, o int) int { return int(int32(rdU32(b, o))) }
func rdF32(b []byte, o int) float64 {
	return clean(float64(math.Float32frombits(rdU32(b, o))))
}
func rdF64(b []byte, o int) float64 {
	if o < 0 || o+8 > len(b) {
		return 0
	}
	return clean(math.Float64frombits(binary.LittleEndian.Uint64(b[o:])))
}
func clean(f float64) float64 {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	return f
}
func rdStr(b []byte, o, max int) string {
	if o < 0 || o >= len(b) {
		return ""
	}
	e := min(o+max, len(b))
	s := b[o:e]
	for i, c := range s {
		if c == 0 {
			s = s[:i]
			break
		}
	}
	return strings.TrimSpace(toUTF8(s))
}
func toUTF8(s []byte) string {
	if utf8.Valid(s) {
		return string(s)
	}
	r := make([]rune, len(s))
	for i, c := range s {
		r[i] = rune(c)
	}
	return string(r)
}
