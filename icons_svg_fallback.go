//go:build nosvg

package main

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"image"
	"image/color"
	"image/png"
	"math"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const svgDecoderName = "fallback"

var errSVGUnsupported = errors.New("complex SVG decoding requires Go 1.26+ or rsvg-convert")

// decodeSVGIcon provides a Go <1.26 and -tags nosvg fallback for SVG icons.
// It first tries rsvg-convert if installed, then falls back to a lightweight
// pure-Go primitive renderer for simple <rect>/<circle> SVGs. Complex SVGs
// without rsvg-convert return errSVGUnsupported so rows fall back cleanly to
// raster theme icons or monogram placeholders.
func decodeSVGIcon(data []byte, px int) (image.Image, error) {
	if rsvg, err := exec.LookPath("rsvg-convert"); err == nil && rsvg != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, rsvg, "-w", strconv.Itoa(px), "-h", strconv.Itoa(px), "-f", "png")
		cmd.Stdin = bytes.NewReader(data)
		if out, err := cmd.Output(); err == nil && len(out) > 0 {
			if img, err := png.Decode(bytes.NewReader(out)); err == nil {
				return img, nil
			}
		}
	}
	return decodeSimpleSVG(data, px)
}

func decodeSimpleSVG(data []byte, px int) (image.Image, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	vw, vh := float64(px), float64(px)
	dst := image.NewRGBA(image.Rect(0, 0, px, px))
	drawn := false

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		attrs := make(map[string]string, len(se.Attr))
		for _, a := range se.Attr {
			attrs[strings.ToLower(a.Name.Local)] = strings.TrimSpace(a.Value)
		}
		switch strings.ToLower(se.Name.Local) {
		case "svg":
			if vb := strings.Fields(strings.ReplaceAll(attrs["viewbox"], ",", " ")); len(vb) == 4 {
				if w, err := parseSVGFloat(vb[2]); err == nil && w > 0 {
					vw = w
				}
				if h, err := parseSVGFloat(vb[3]); err == nil && h > 0 {
					vh = h
				}
			} else {
				if w, err := parseSVGFloat(attrs["width"]); err == nil && w > 0 {
					vw = w
				}
				if h, err := parseSVGFloat(attrs["height"]); err == nil && h > 0 {
					vh = h
				}
			}
		case "rect":
			col, ok := parseSVGFill(attrs["fill"])
			if !ok {
				continue
			}
			x, _ := parseSVGFloat(attrs["x"])
			y, _ := parseSVGFloat(attrs["y"])
			w, _ := parseSVGFloat(attrs["width"])
			h, _ := parseSVGFloat(attrs["height"])
			if w <= 0 || h <= 0 {
				continue
			}
			sx, sy := float64(px)/vw, float64(px)/vh
			x0, y0 := int(math.Floor(x*sx)), int(math.Floor(y*sy))
			x1, y1 := int(math.Ceil((x+w)*sx)), int(math.Ceil((y+h)*sy))
			for py := maxInt(0, y0); py < minInt(px, y1); py++ {
				for pxIdx := maxInt(0, x0); pxIdx < minInt(px, x1); pxIdx++ {
					dst.SetRGBA(pxIdx, py, col)
				}
			}
			drawn = true
		case "circle":
			col, ok := parseSVGFill(attrs["fill"])
			if !ok {
				continue
			}
			cx, _ := parseSVGFloat(attrs["cx"])
			cy, _ := parseSVGFloat(attrs["cy"])
			r, _ := parseSVGFloat(attrs["r"])
			if r <= 0 {
				continue
			}
			sx, sy := float64(px)/vw, float64(px)/vh
			scx, scy, sr := cx*sx, cy*sy, r*math.Min(sx, sy)
			sr2 := sr * sr
			for py := 0; py < px; py++ {
				dy := float64(py) + 0.5 - scy
				for pxIdx := 0; pxIdx < px; pxIdx++ {
					dx := float64(pxIdx) + 0.5 - scx
					if dx*dx+dy*dy <= sr2 {
						dst.SetRGBA(pxIdx, py, col)
					}
				}
			}
			drawn = true
		}
	}
	if !drawn {
		return nil, errSVGUnsupported
	}
	return dst, nil
}

func parseSVGFloat(s string) (float64, error) {
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(s, "px"), "%"))
	if s == "" {
		return 0, errors.New("empty")
	}
	return strconv.ParseFloat(s, 64)
}

func parseSVGFill(s string) (color.RGBA, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" || s == "none" || s == "transparent" {
		return color.RGBA{}, false
	}
	if strings.HasPrefix(s, "#") {
		h := s[1:]
		if len(h) == 3 {
			h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
		}
		if len(h) == 6 {
			v, err := strconv.ParseUint(h, 16, 32)
			if err == nil {
				return color.RGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 0xff}, true
			}
		}
	}
	return color.RGBA{}, false
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
