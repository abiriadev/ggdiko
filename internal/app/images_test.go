package app

import (
	"bytes"
	"encoding/hex"
	"image"
	"testing"
)

// TestWebPColors keeps the lossy WebP of Discord's media proxy in its own
// colors: its light and colors run from 16 to 235, which the decoder of
// golang.org/x/image takes for 0 to 255, and all is paler.
func TestWebPColors(t *testing.T) {
	data, err := hex.DecodeString("52494646400000005745425056503820340000003002009d012a1000100000c01225a00274ba01f801f80004680000" +
		"fefa45cbff779ab0d377f5adfff5a39fae89feb473ff595800")
	if err != nil {
		t.Fatal(err)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if r, g, b, _ := img.At(8, 8).RGBA(); r>>8 < 250 || g>>8 > 5 || b>>8 > 5 {
		t.Errorf("pure red is %d %d %d", r>>8, g>>8, b>>8)
	}
}
