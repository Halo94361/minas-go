// Command genicon 生成 minas-go 的品牌 SVG、PNG 与 Windows ICO 图标资源。
// 运行方式：go run ./scripts/genicon
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

const viewSize = 64.0

type rectShape struct {
	x, y, w, h, r float64
	color         string
}

var shapes = []rectShape{
	// 左侧绿色竖向硬盘盘位：绿色托架本体、深绿把手槽与青色指示灯
	{x: 10, y: 8, w: 20, h: 48, r: 5, color: "#26A66B"},
	{x: 16, y: 15, w: 8, h: 24, r: 4, color: "#187A4C"},
	{x: 17, y: 45, w: 6, h: 6, r: 3, color: "#5CF2EC"},
	// 右侧同款绿色竖向硬盘盘位：复制左盘位
	{x: 34, y: 8, w: 20, h: 48, r: 5, color: "#26A66B"},
	{x: 40, y: 15, w: 8, h: 24, r: 4, color: "#187A4C"},
	{x: 41, y: 45, w: 6, h: 6, r: 3, color: "#5CF2EC"},
}

func main() {
	root := "."
	svgPath := filepath.Join(root, "internal", "ui", "brand", "icon.svg")
	pngPath := filepath.Join(root, "internal", "ui", "brand", "icon.png")
	icoDir := filepath.Join(root, "assets")
	if err := os.MkdirAll(filepath.Dir(svgPath), 0o755); err != nil {
		panic(err)
	}
	if err := os.MkdirAll(icoDir, 0o755); err != nil {
		panic(err)
	}

	if err := os.WriteFile(svgPath, []byte(renderSVG()), 0o644); err != nil {
		panic(err)
	}
	fmt.Println("wrote", svgPath)

	master := renderMaster(1024)
	iconPNG := encodePNG(resizeBox(master, 256))
	if err := os.WriteFile(pngPath, iconPNG, 0o644); err != nil {
		panic(err)
	}
	fmt.Println("wrote", pngPath)

	sizes := []int{16, 24, 32, 48, 64, 128, 256}
	pngs := make([][]byte, len(sizes))
	for i, s := range sizes {
		pngs[i] = encodePNG(resizeBox(master, s))
	}
	icoBytes := buildICO(sizes, pngs)
	icoPath := filepath.Join(icoDir, "icon.ico")
	if err := os.WriteFile(icoPath, icoBytes, 0o644); err != nil {
		panic(err)
	}
	fmt.Println("wrote", icoPath)
}

func renderSVG() string {
	var b bytes.Buffer
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64" width="64" height="64">` + "\n")
	for _, s := range shapes {
		fmt.Fprintf(&b, `  <rect x="%g" y="%g" width="%g" height="%g" rx="%g" fill="%s"/>`+"\n", s.x, s.y, s.w, s.h, s.r, s.color)
	}
	b.WriteString("</svg>\n")
	return b.String()
}

func hexRGB(hex string) color.NRGBA {
	var r, g, b uint8
	fmt.Sscanf(hex, "#%02x%02x%02x", &r, &g, &b)
	return color.NRGBA{R: r, G: g, B: b, A: 255}
}

func sdRoundBox(px, py, cx, cy, hx, hy, r float64) float64 {
	qx := math.Abs(px-cx) - (hx - r)
	qy := math.Abs(py-cy) - (hy - r)
	outX := math.Max(qx, 0)
	outY := math.Max(qy, 0)
	return math.Hypot(outX, outY) + math.Min(math.Max(qx, qy), 0) - r
}

func renderMaster(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	type prepared struct {
		cx, cy, hx, hy, r float64
		c                 color.NRGBA
	}
	pre := make([]prepared, len(shapes))
	scale := float64(size) / viewSize
	for i, s := range shapes {
		pre[i] = prepared{
			cx: (s.x + s.w/2) * scale, cy: (s.y + s.h/2) * scale,
			hx: s.w / 2 * scale, hy: s.h / 2 * scale, r: s.r * scale,
			c: hexRGB(s.color),
		}
	}
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			var pr, pg, pb, pa float64
			for _, s := range pre {
				d := sdRoundBox(px, py, s.cx, s.cy, s.hx, s.hy, s.r)
				cov := math.Max(0, math.Min(1, 0.5-d/scale*64))
				a := cov * (float64(s.c.A) / 255)
				pr = float64(s.c.R)*a + pr*(1-a)
				pg = float64(s.c.G)*a + pg*(1-a)
				pb = float64(s.c.B)*a + pb*(1-a)
				pa = a + pa*(1-a)
			}
			if pa > 0 {
				img.SetNRGBA(x, y, color.NRGBA{
					R: uint8(pr/pa + 0.5),
					G: uint8(pg/pa + 0.5),
					B: uint8(pb/pa + 0.5),
					A: uint8(pa*255 + 0.5),
				})
			}
		}
	}
	return img
}

// resizeBox 使用面积平均并保留预乘 alpha 的方式缩放图像。
func resizeBox(src *image.NRGBA, size int) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	sx := float64(w) / float64(size)
	sy := float64(h) / float64(size)
	for y := 0; y < size; y++ {
		y0 := float64(y) * sy
		y1 := float64(y+1) * sy
		for x := 0; x < size; x++ {
			x0 := float64(x) * sx
			x1 := float64(x+1) * sx
			var pr, pg, pb, pa, weightSum float64
			ix0, ix1 := int(math.Floor(x0)), int(math.Ceil(x1))
			iy0, iy1 := int(math.Floor(y0)), int(math.Ceil(y1))
			for yy := iy0; yy < iy1; yy++ {
				wy := math.Min(y1, float64(yy+1)) - math.Max(y0, float64(yy))
				if wy <= 0 {
					continue
				}
				for xx := ix0; xx < ix1; xx++ {
					wx := math.Min(x1, float64(xx+1)) - math.Max(x0, float64(xx))
					wt := wx * wy
					c := src.NRGBAAt(clampInt(xx, 0, w-1), clampInt(yy, 0, h-1))
					a := float64(c.A) / 255
					pr += float64(c.R) * a * wt
					pg += float64(c.G) * a * wt
					pb += float64(c.B) * a * wt
					pa += a * wt
					weightSum += wt
				}
			}
			if weightSum > 0 && pa > 0 {
				aNorm := pa / weightSum
				dst.SetNRGBA(x, y, color.NRGBA{
					R: uint8(pr/pa + 0.5),
					G: uint8(pg/pa + 0.5),
					B: uint8(pb/pa + 0.5),
					A: uint8(aNorm*255 + 0.5),
				})
			}
		}
	}
	return dst
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func encodePNG(img image.Image) []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func buildICO(sizes []int, pngs [][]byte) []byte {
	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, [3]uint16{0, 1, uint16(len(sizes))})
	offset := 6 + 16*len(sizes)
	for i, s := range sizes {
		dim := byte(s)
		if s >= 256 {
			dim = 0
		}
		out.Write([]byte{dim, dim, 0, 0})
		_ = binary.Write(&out, binary.LittleEndian, [2]uint16{1, 32})
		_ = binary.Write(&out, binary.LittleEndian, [2]uint32{uint32(len(pngs[i])), uint32(offset)})
		offset += len(pngs[i])
	}
	for _, p := range pngs {
		out.Write(p)
	}
	return out.Bytes()
}
