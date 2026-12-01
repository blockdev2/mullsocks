// Package globe draws the Earth as braille text: an orthographic view centred
// on a point, from Natural Earth 1:50m land polygons (public domain)
// rasterised at 0.25° by scripts/gen_landmask.py.
package globe

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"io"
	"math"
	"sync"
)

const maskW, maskH = 1440, 720 // 0.25° cells, row 0 = 90°N, column 0 = 180°W

//go:embed land.bin.gz
var landGz []byte

var land = sync.OnceValue(func() []byte {
	r, err := gzip.NewReader(bytes.NewReader(landGz))
	if err != nil {
		panic(err)
	}
	b, err := io.ReadAll(r)
	if err != nil || len(b) != maskW*maskH/8 {
		panic("globe: corrupt land mask")
	}
	return b
})

// IsLand reports whether a latitude/longitude (degrees) is on land.
func IsLand(lat, lon float64) bool {
	row := int((90 - lat) * 4)
	col := int(math.Floor((lon+180)*4)) % maskW
	if col < 0 {
		col += maskW
	}
	row = min(max(row, 0), maskH-1)
	i := row*maskW + col
	return land()[i/8]&(0x80>>(i%8)) != 0
}

// Cell kinds, for colouring.
const (
	Empty = iota // ocean or space: draw nothing
	Edge         // only the globe's rim
	Land         // has land dots
)

// Picture is a w×h grid of braille runes plus what each cell contains.
type Picture struct {
	Runes [][]rune
	Kinds [][]int
	// MarkX, MarkY is the cell of the marked point; MarkOK is false when it
	// is on the far side of the globe.
	MarkX, MarkY int
	MarkOK       bool
}

// braille dot bits for a 2×4 cell, indexed [y][x].
var dot = [4][2]rune{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}

// Render draws the globe in a w×h cell box, rotated so (lat, lon) faces the
// viewer, and locates the point (mlat, mlon) on it. Terminal cells are about
// twice as tall as wide, so a 2×4 braille cell has square dots.
func Render(w, h int, lat, lon, mlat, mlon float64) Picture {
	p := Picture{Runes: make([][]rune, h), Kinds: make([][]int, h)}
	for y := range p.Runes {
		p.Runes[y] = make([]rune, w)
		p.Kinds[y] = make([]int, w)
		for x := range p.Runes[y] {
			p.Runes[y][x] = ' '
		}
	}
	pw, ph := 2*w, 4*h
	r := float64(min(pw, ph))/2 - 1
	if r < 2 {
		return p
	}
	cx, cy := float64(pw)/2, float64(ph)/2
	phi0, lam0 := lat*math.Pi/180, lon*math.Pi/180
	sp, cp := math.Sin(phi0), math.Cos(phi0)
	bits := make([][]rune, h)
	for y := range bits {
		bits[y] = make([]rune, w)
	}
	for py := 0; py < ph; py++ {
		for px := 0; px < pw; px++ {
			x, y := (float64(px)+0.5-cx)/r, (cy-float64(py)-0.5)/r
			rho2 := x*x + y*y
			if rho2 > 1 {
				continue
			}
			z := math.Sqrt(1 - rho2)
			cell, b := &p.Kinds[py/4][px/2], dot[py%4][px%2]
			// inverse orthographic projection
			la := math.Asin(z*sp + y*cp)
			lo := lam0 + math.Atan2(x, z*cp-y*sp)
			if IsLand(la*180/math.Pi, lo*180/math.Pi) {
				bits[py/4][px/2] |= b
				*cell = Land
			} else if rho2 > (1-1.6/r)*(1-1.6/r) && *cell == Empty {
				bits[py/4][px/2] |= b
				*cell = Edge
			}
		}
	}
	for y := range bits {
		for x, b := range bits[y] {
			if b != 0 {
				p.Runes[y][x] = 0x2800 + b
			}
		}
	}
	// forward orthographic projection of the marked point
	ph1, dl := mlat*math.Pi/180, mlon*math.Pi/180-lam0
	if sp*math.Sin(ph1)+cp*math.Cos(ph1)*math.Cos(dl) > 0 {
		x := math.Cos(ph1) * math.Sin(dl)
		y := cp*math.Sin(ph1) - sp*math.Cos(ph1)*math.Cos(dl)
		p.MarkX, p.MarkY = int(cx+x*r)/2, int(cy-y*r)/4
		p.MarkOK = p.MarkX >= 0 && p.MarkX < w && p.MarkY >= 0 && p.MarkY < h
	}
	return p
}
