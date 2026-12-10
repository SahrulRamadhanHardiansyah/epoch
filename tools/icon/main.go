// Command icon renders Epoch's application icon and tray ICO.
// It is deterministic and depends only on the standard library.
package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
)

type rgba struct{ r, g, b, a float64 }

var (
	bgTop     = rgba{0x0d / 255.0, 0x0d / 255.0, 0x10 / 255.0, 1}
	bgBottom  = rgba{0x09 / 255.0, 0x09 / 255.0, 0x0b / 255.0, 1}
	borderCol = rgba{0x27 / 255.0, 0x27 / 255.0, 0x2a / 255.0, 1}
	trackCol  = rgba{0x3f / 255.0, 0x3f / 255.0, 0x46 / 255.0, 1}
	mutedCol  = rgba{0x52 / 255.0, 0x52 / 255.0, 0x5b / 255.0, 1}
	blue      = rgba{0x3b / 255.0, 0x82 / 255.0, 0xf6 / 255.0, 1}
	lightCol  = rgba{0xa1 / 255.0, 0xa1 / 255.0, 0xaa / 255.0, 1}
	green     = rgba{0x10 / 255.0, 0xb9 / 255.0, 0x81 / 255.0, 1}
)

// render produces a square NRGBA icon at unit-relative coordinates.
func render(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	s := float64(size)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			px := float64(x) + 0.5
			py := float64(y) + 0.5
			u, v := px/s, py/s

			// Rounded square body.
			radius := 0.225
			d := roundedBox(u-0.5, v-0.5, 0.5, 0.5, radius)
			coverage := clamp01(0.5 - d*s)
			if coverage <= 0 {
				img.SetNRGBA(x, y, color.NRGBA{})
				continue
			}

			t := clamp01((v - 0.08) / 0.84)
			base := mix(bgTop, bgBottom, t)
			c := color.NRGBA{
				R: to8(base.r), G: to8(base.g), B: to8(base.b), A: to8(coverage),
			}

			// Inset hairline border.
			borderD := math.Abs(roundedBox(u-0.5, v-0.5, 0.488, 0.488, radius-0.008))
			borderA := clamp01(0.5 - (borderD-0.0016)*s) * 0.9
			if borderA > 0 {
				c = blend(c, borderCol, borderA)
			}

			// Timeline track.
			trackD := segment(px, py, 0.235*s, 0.60*s, 0.765*s, 0.60*s)
			trackA := clamp01(0.5 - (trackD-0.010*s))
			if trackA > 0 {
				c = blend(c, trackCol, trackA)
			}

			// Branch curve rising to the right.
			branchA := bezierCoverage(px, py, s)
			if branchA > 0 {
				c = blend(c, green, branchA)
			}

			// Timeline nodes.
			nodes := []struct {
				x, y, r float64
				col     rgba
			}{
				{0.355, 0.60, 0.052, mutedCol},
				{0.515, 0.60, 0.062, blue},
				{0.675, 0.60, 0.052, lightCol},
				{0.715, 0.345, 0.040, green},
			}
			for _, n := range nodes {
				nd := math.Hypot(u-n.x, v-n.y) * s
				na := clamp01(0.5 - (nd - n.r*s))
				if na > 0 {
					c = blend(c, n.col, na)
				}
			}

			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

// bezierCoverage draws the quadratic curve from the centre node to the branch
// node, approximated by short capsules.
func bezierCoverage(px, py, s float64) float64 {
	p0x, p0y := 0.515*s, 0.545*s
	p1x, p1y := 0.60*s, 0.36*s
	p2x, p2y := 0.715*s, 0.37*s
	best := math.Inf(1)
	steps := 48
	prevX, prevY := p0x, p0y
	for i := 1; i <= steps; i++ {
		t := float64(i) / float64(steps)
		mt := 1 - t
		x := mt*mt*p0x + 2*mt*t*p1x + t*t*p2x
		y := mt*mt*p0y + 2*mt*t*p1y + t*t*p2y
		if d := segment(px, py, prevX, prevY, x, y); d < best {
			best = d
		}
		prevX, prevY = x, y
	}
	return clamp01(0.5 - (best - 0.008*s))
}

func segment(px, py, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	len2 := dx*dx + dy*dy
	if len2 == 0 {
		return math.Hypot(px-ax, py-ay)
	}
	t := ((px-ax)*dx + (py-ay)*dy) / len2
	t = math.Max(0, math.Min(1, t))
	return math.Hypot(px-(ax+t*dx), py-(ay+t*dy))
}

// roundedBox returns the signed distance to a rounded box centred at (cx,cy).
func roundedBox(x, y, halfW, halfH, radius float64) float64 {
	qx := math.Abs(x) - halfW + radius
	qy := math.Abs(y) - halfH + radius
	outside := math.Hypot(math.Max(qx, 0), math.Max(qy, 0))
	inside := math.Min(math.Max(qx, qy), 0)
	return outside + inside - radius
}

func blend(base color.NRGBA, overlay rgba, alpha float64) color.NRGBA {
	a := clamp01(alpha)
	return color.NRGBA{
		R: to8(mix1(float64(base.R)/255, overlay.r, a)),
		G: to8(mix1(float64(base.G)/255, overlay.g, a)),
		B: to8(mix1(float64(base.B)/255, overlay.b, a)),
		A: base.A,
	}
}

func mix(a, b rgba, t float64) rgba {
	return rgba{mix1(a.r, b.r, t), mix1(a.g, b.g, t), mix1(a.b, b.b, t), mix1(a.a, b.a, t)}
}

func mix1(a, b, t float64) float64 { return a + (b-a)*t }

func clamp01(v float64) float64 { return math.Max(0, math.Min(1, v)) }

func to8(v float64) uint8 {
	return uint8(math.Round(math.Max(0, math.Min(1, v)) * 255))
}

// encodePNG returns PNG bytes for an NRGBA image.
func encodePNG(img image.Image) []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		log.Fatal(err)
	}
	return buf.Bytes()
}

// downscale does a box filter to the requested size.
func downscale(src *image.NRGBA, size int) *image.NRGBA {
	w := src.Bounds().Dx()
	scale := w / size
	if scale < 1 {
		scale = 1
	}
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var r, g, b, a float64
			count := 0.0
			for sy := 0; sy < scale; sy++ {
				for sx := 0; sx < scale; sx++ {
					c := src.NRGBAAt(x*scale+sx, y*scale+sy)
					r += float64(c.R)
					g += float64(c.G)
					b += float64(c.B)
					a += float64(c.A)
					count++
				}
			}
			dst.SetNRGBA(x, y, color.NRGBA{
				R: uint8(r / count), G: uint8(g / count), B: uint8(b / count), A: uint8(a / count),
			})
		}
	}
	return dst
}

// buildICO assembles a PNG-compressed ICO file.
func buildICO(pngs map[int][]byte, order []int) []byte {
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(len(order)))

	offset := 6 + 16*len(order)
	type entry struct {
		size   int
		offset int
	}
	entries := make([]entry, 0, len(order))
	for _, size := range order {
		data := pngs[size]
		entries = append(entries, entry{size: size, offset: offset})
		offset += len(data)
	}
	for _, e := range entries {
		dim := byte(e.size)
		if e.size >= 256 {
			dim = 0
		}
		buf.WriteByte(dim)
		buf.WriteByte(dim)
		buf.WriteByte(0)
		buf.WriteByte(0)
		_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
		_ = binary.Write(&buf, binary.LittleEndian, uint16(32))
		_ = binary.Write(&buf, binary.LittleEndian, uint32(len(pngs[e.size])))
		_ = binary.Write(&buf, binary.LittleEndian, uint32(e.offset))
	}
	for _, size := range order {
		buf.Write(pngs[size])
	}
	return buf.Bytes()
}

func main() {
	root := "."
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	buildDir := filepath.Join(root, "build")
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		log.Fatal(err)
	}
	master := render(1024)
	if err := os.WriteFile(filepath.Join(buildDir, "appicon.png"), encodePNG(master), 0o644); err != nil {
		log.Fatal(err)
	}
	sizes := []int{16, 24, 32, 48, 64, 128, 256}
	pngs := make(map[int][]byte, len(sizes))
	for _, size := range sizes {
		img := master
		if size < 1024 {
			img = downscale(master, size)
		}
		pngs[size] = encodePNG(img)
	}
	if err := os.WriteFile(filepath.Join(buildDir, "tray.png"), pngs[32], 0o644); err != nil {
		log.Fatal(err)
	}
	ico := buildICO(pngs, sizes)
	if err := os.WriteFile(filepath.Join(buildDir, "tray.ico"), ico, 0o644); err != nil {
		log.Fatal(err)
	}
	log.Printf("icons written to %s", buildDir)
}
