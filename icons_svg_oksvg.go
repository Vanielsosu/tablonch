//go:build !nosvg

package main

import (
	"bytes"
	"image"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
)

const svgDecoderName = "oksvg"

// decodeSVGIcon rasterizes an SVG document at the requested pixel size using oksvg.
func decodeSVGIcon(data []byte, px int) (image.Image, error) {
	icon, err := oksvg.ReadIconStream(bytes.NewReader(data), oksvg.IgnoreErrorMode)
	if err != nil {
		return nil, err
	}
	icon.SetTarget(0, 0, float64(px), float64(px))
	dst := image.NewRGBA(image.Rect(0, 0, px, px))
	scanner := rasterx.NewScannerGV(px, px, dst, dst.Bounds())
	dasher := rasterx.NewDasher(px, px, scanner)
	icon.Draw(dasher, 1.0)
	return dst, nil
}
