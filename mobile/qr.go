// SPDX-License-Identifier: MIT

package mobile

import (
	"image"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

// DecodeQR reads a QR code from a camera picture, given as one luminance
// byte per pixel, row by row (the app converts the photo), and returns its
// text, or "" if it found none. It tries the picture as it is and inverted:
// a code photographed from a dark terminal window has light modules on
// dark, the reverse of a printed one (package qr draws it that way).
func DecodeQR(width, height int, luminance []byte) string {
	if width <= 0 || height <= 0 || len(luminance) < width*height {
		return ""
	}
	img := &image.Gray{Pix: luminance, Stride: width, Rect: image.Rect(0, 0, width, height)}
	src := gozxing.NewLuminanceSourceFromImage(img)
	hints := map[gozxing.DecodeHintType]interface{}{gozxing.DecodeHintType_TRY_HARDER: true}
	for _, s := range []gozxing.LuminanceSource{src, src.Invert()} {
		bmp, err := gozxing.NewBinaryBitmap(gozxing.NewHybridBinarizer(s))
		if err != nil {
			continue
		}
		if res, err := qrcode.NewQRCodeReader().Decode(bmp, hints); err == nil {
			return res.GetText()
		}
	}
	return ""
}
