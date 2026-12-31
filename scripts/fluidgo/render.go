package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Small Lucide paths otherwise leave very large vertex buffers in the GPU
// queue. Rasterize on cache misses only, retaining the usual tint and LRU.
const iconSource = `package gpudraw

import (
	"github.com/srwiley/rasterx"
	"github.com/wailsapp/wails/v3/internal/fluidui/gpu"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
	"golang.org/x/image/math/fixed"
	"image"
	"image/color"
	"math"
)

func rasterIcon(k iconKey, w, h int) *gpu.Image {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	scan := rasterx.NewScannerGV(w, h, dst, dst.Bounds())
	ink := color.NRGBA{255, 255, 255, k.alpha}
	stroke := rasterx.NewStroker(w, h, scan)
	stroke.SetStroke(fixed.Int26_6(math.Round(k.width*64)), 4*64, rasterx.RoundCap, rasterx.RoundCap, rasterx.RoundGap, rasterx.Round)
	for e := range k.icon.Elements() {
		var path rasterx.Path
		for c := range e.Commands() {
			pt := func(i int) fixed.Point26_6 {
				return fixed.Point26_6{X: fixed.Int26_6(math.Round((float64(c.Args[i])*k.size/24 + k.fx) * 64)), Y: fixed.Int26_6(math.Round((float64(c.Args[i+1])*k.size/24 + k.fy) * 64))}
			}
			switch c.Op {
			case lucide.MoveTo:
				path.Start(pt(0))
			case lucide.LineTo:
				path.Line(pt(0))
			case lucide.QuadTo:
				path.QuadBezier(pt(0), pt(2))
			case lucide.CubicTo:
				path.CubeBezier(pt(0), pt(2), pt(4))
			case lucide.ClosePath:
				path.Stop(true)
			}
		}
		if e.Filled() {
			fill := rasterx.NewFiller(w, h, scan)
			fill.SetColor(ink)
			path.AddTo(fill)
			fill.Draw()
			fill.Clear()
		}
		stroke.SetColor(ink)
		path.AddTo(stroke)
		stroke.Draw()
		stroke.Clear()
	}
	return gpu.NewImageFromImage(dst)
}
`

// Large static CJK fonts need only the outlines used by the current text.
// Variable fonts still need all point counts to build the variation table.
const lazyGlyph = `
func (f *Font) unitermGlyph(id tables.GlyphID) tables.Glyph {
	if f.unitermLoca == nil {
		return f.glyf[id]
	}
	start, end := f.unitermLoca[id], f.unitermLoca[int(id)+1]
	if start >= end || uint64(end) > uint64(len(f.unitermRaw)) {
		return tables.Glyph{}
	}
	g, _, err := tables.ParseGlyph(f.unitermRaw[start:end])
	if err != nil {
		return tables.Glyph{}
	}
	return g
}
`

func adaptRendering(local string) error {
	target := os.Getenv("GOOS")
	if target == "" {
		target = runtime.GOOS
	}
	if target != "windows" {
		return nil
	}
	root := filepath.Join(local, "internal", "fluidui")
	if err := os.WriteFile(filepath.Join(root, "gpudraw", "uniterm_icon.go"), []byte(iconSource), 0600); err != nil {
		return err
	}
	return applyAdaptations(root, []sourceEdit{
		// Let the skin use the same logical font and icon sizes as the retained
		// controls. Wails 3.2 otherwise paints every button at 13/16px.
		{"borealis/paint.go", [][2]string{
			{"r.DrawControlLabel(content, w, fluidui.TextProps{Size: 13, Weight: 500}, fg)", `size := w.Size
            if size<=0 {size=12}
            r.DrawControlLabel(content, w, fluidui.TextProps{Size: size, Weight: 500}, fg)`},
		}, ""},
		{"../../pkg/fluidui/component_icons.go", [][2]string{
			{"style := buttonLabelStyle", `style := buttonLabelStyle
            if textStyle.Size > 0 {
              style.iconSize = min(bounds.H, textStyle.Size*14/12)
              style.gap = textStyle.Size/2
            }`},
		}, ""},
		// Drop oversized render targets after restoring a maximized window.
		{"internal/gputarget/size.go", [][2]string{
			{"int64(previous.X)*int64(previous.Y) > 4*int64(next.X)*int64(next.Y)", "int64(previous.X)*int64(previous.Y)*2 > 3*int64(next.X)*int64(next.Y)"},
		}, ""},
		// Windows clients can have fractional DIP sizes. Cover the last pixel
		// with the integer layout, but use the real DPI for both input and paint.
		{"gpu/internal/ui/context.go", [][2]string{
			{"directScreen bool", "directScreen bool\n unitermScale float64"},
			{"ow, oh, resized := c.layoutGame(outsideWidth, outsideHeight, screenWidth, screenHeight)", `c.unitermScale = 0
			if c.directScreen && deviceScaleFactor > 0 && screenWidth > 0 && screenHeight > 0 {
				w := float64(screenWidth)/deviceScaleFactor
				h := float64(screenHeight)/deviceScaleFactor
				if math.Abs(w-outsideWidth) <= 1 && math.Abs(h-outsideHeight) <= 1 {
					outsideWidth, outsideHeight = math.Ceil(w), math.Ceil(h)
					c.unitermScale = deviceScaleFactor
				}
			}
			ow, oh, resized := c.layoutGame(outsideWidth, outsideHeight, screenWidth, screenHeight)`},
			{"return scale, 0, 0", `if s := c.unitermScale; s > 0 && c.offscreenWidth == math.Ceil(sw/s) && c.offscreenHeight == math.Ceil(sh/s) {
				return s, 0, 0
			}
			return scale, 0, 0`},
		}, ""},
		{"gpudraw/icon.go", [][2]string{{"tile = b.renderIconTile(key, w, h)", "if max(w,h)<=128 { tile=rasterIcon(key,w,h) } else { tile=b.renderIconTile(key,w,h) }"}}, ""},
		// Match the web UI's Segoe UI -> Microsoft YaHei order. Keep the
		// system resolver for emoji, missing fonts and unsupported characters.
		{"gpudraw/fonts.go", [][2]string{
			{"type fontFallback struct {", "type fontFallback struct {\n yahei *text.GoTextFaceSource\n triedYaHei bool"},
			{"source := f.chooseSystem(cluster, family, weight, emoji)", `if !emoji {
    if !f.triedYaHei {
     f.triedYaHei = true
     if dir := os.Getenv("WINDIR"); dir != "" {
      f.yahei, _ = f.load(FontFile{Path: dir + "\\Fonts\\msyh.ttc"})
     }
    }
    if f.yahei != nil {
     if supported, _ := sourceSupports(f.yahei,cluster); supported {return f.yahei}
    }
   }
   source := f.chooseSystem(cluster, family, weight, emoji)`},
		}, ""},
		// Snap CJK origins in physical pixels, leaving measured advances intact.
		{"gpudraw/text.go", [][2]string{
			{"b.glyphCurve = smoothingCurve(size*b.scale, c)", `b.glyphCurve = smoothingCurve(size*b.scale, c)
 } else if size*b.scale <= 22 { b.glyphCurve = 1.18`},
			{"glyph := f.glyphs[index]", `glyph := f.glyphs[index]
			if face := glyph.GoTextFace(); face != nil && f.fallback != nil && face.Source == f.fallback.yahei {
				origin := glyph.OriginX + glyph.OriginOffsetX + x*b.scale + offset
				offset += math.Round(origin) - origin
			}`},
		}, ""},
		{"typesetting/font/font.go", [][2]string{
			{"type Font struct {", "type Font struct {\n unitermRaw []byte\n unitermLoca []uint32"},
			{"out.glyf, _ = tables.ParseGlyf(raw, loca)", `if len(loca)>10000 && len(out.fvar)==0 {
 out.unitermRaw, out.unitermLoca = raw, loca
 out.glyf = make(tables.Glyf,len(loca)-1)
 } else {out.glyf, _ = tables.ParseGlyf(raw, loca)}`}}, lazyGlyph},
		{"typesetting/font/glyphs.go", [][2]string{{"f.glyf[gid]", "f.unitermGlyph(gid)"}}, ""},
		{"typesetting/font/metrics.go", [][2]string{{"f.glyf[glyph]", "f.unitermGlyph(glyph)"}}, ""},
	})
}

type sourceEdit struct {
	name   string
	edits  [][2]string
	suffix string
}

func applyAdaptations(root string, files []sourceEdit) error {
	for _, file := range files {
		path := filepath.Join(root, file.name)
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		s := string(src)
		for _, edit := range file.edits {
			if strings.Count(s, edit[0]) != 1 {
				return fmt.Errorf("unexpected Wails source in %s: %s", file.name, edit[0])
			}
			s = strings.Replace(s, edit[0], edit[1], 1)
		}
		if err = os.Chmod(path, 0600); err != nil {
			return err
		}
		if err = os.WriteFile(path, []byte(s+file.suffix), 0600); err != nil {
			return err
		}
	}
	return nil
}
