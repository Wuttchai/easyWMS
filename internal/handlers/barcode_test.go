package handlers

import (
	"bytes"
	"image/png"
	"testing"
)

func TestBarcodePNG(t *testing.T) {
	for _, value := range []string{"885000000001", "UI-P", "mixedCase-123", "SKU'\"<>&"} {
		data, err := barcodePNG(value)
		if err != nil {
			t.Fatal(value, err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Dy() != 120 {
			t.Fatal("incorrect image height")
		}
		black := 0
		for x := 0; x < img.Bounds().Dx(); x++ {
			r, _, _, _ := img.At(x, 60).RGBA()
			if r == 0 {
				black++
			}
			if (x < 20 || x >= img.Bounds().Dx()-20) && r != 65535 {
				t.Fatal("quiet zone is not white")
			}
		}
		if black < 20 {
			t.Fatal("barcode has no bars")
		}
	}
	for _, value := range []string{"", "ภาษาไทย", "line\nbreak", string(make([]byte, 81))} {
		if _, err := barcodePNG(value); err == nil {
			t.Fatalf("accepted unsupported barcode %q", value)
		}
	}
}
