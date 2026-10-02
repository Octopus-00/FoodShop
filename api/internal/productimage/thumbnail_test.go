package productimage

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strconv"
	"testing"
)

func TestThumbnailDimensions(t *testing.T) {
	for _, test := range []struct {
		name                        string
		width, height, wantW, wantH int
	}{
		{"square", 1024, 1024, 320, 320},
		{"landscape", 1600, 1200, 320, 240},
		{"portrait", 1200, 1600, 240, 320},
		{"exact_width", 320, 200, 320, 200},
		{"small", 200, 200, 200, 200},
	} {
		t.Run(test.name, func(t *testing.T) {
			result, err := RenderThumbnail(encodeJPEG(t, test.width, test.height))
			if err != nil {
				t.Fatal(err)
			}
			assertThumbnail(t, result, ThumbnailJPEG, test.wantW, test.wantH)
		})
	}
}

func TestThumbnailFormatsAndTransparency(t *testing.T) {
	opaque := image.NewNRGBA(image.Rect(0, 0, 400, 200))
	fill(opaque, color.NRGBA{R: 30, G: 80, B: 160, A: 255})
	partial := image.NewNRGBA(image.Rect(0, 0, 400, 200))
	fill(partial, color.NRGBA{R: 30, G: 80, B: 160, A: 255})
	partial.SetNRGBA(20, 20, color.NRGBA{R: 30, G: 80, B: 160, A: 127})
	transparent := image.NewNRGBA(image.Rect(0, 0, 400, 200))
	fill(transparent, color.NRGBA{R: 30, G: 80, B: 160, A: 255})
	transparent.SetNRGBA(20, 20, color.NRGBA{})

	for _, test := range []struct {
		name   string
		data   []byte
		format ThumbnailFormat
	}{
		{"jpeg", encodeJPEG(t, 400, 200), ThumbnailJPEG},
		{"opaque_png", encodePNG(t, opaque), ThumbnailJPEG},
		{"partial_alpha_png", encodePNG(t, partial), ThumbnailPNG},
		{"transparent_pixel_png", encodePNG(t, transparent), ThumbnailPNG},
	} {
		t.Run(test.name, func(t *testing.T) {
			result, err := RenderThumbnail(test.data)
			if err != nil {
				t.Fatal(err)
			}
			assertThumbnail(t, result, test.format, 320, 160)
			if test.format == ThumbnailPNG {
				decoded, _, err := image.Decode(bytes.NewReader(result.Data))
				if err != nil {
					t.Fatal(err)
				}
				if opaque, ok := decoded.(interface{ Opaque() bool }); !ok || opaque.Opaque() {
					t.Fatal("useful source alpha was not preserved")
				}
			}
		})
	}
}

func TestTransparencyDetectionAcrossImageImplementations(t *testing.T) {
	rgba := image.NewRGBA(image.Rect(0, 0, 2, 2))
	fill(rgba, color.RGBA{R: 1, A: 255})
	if hasTransparency(rgba) {
		t.Fatal("opaque RGBA classified as transparent")
	}
	rgba.SetRGBA(1, 1, color.RGBA{R: 1, A: 128})
	if !hasTransparency(rgba) {
		t.Fatal("partial RGBA alpha ignored")
	}

	nrgba := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	fill(nrgba, color.NRGBA{R: 1, A: 255})
	if hasTransparency(nrgba) {
		t.Fatal("opaque NRGBA classified as transparent")
	}
	nrgba.SetNRGBA(1, 1, color.NRGBA{})
	if !hasTransparency(nrgba) {
		t.Fatal("transparent NRGBA pixel ignored")
	}

	generic := genericImage{Image: image.NewUniform(color.NRGBA{R: 1, A: 128}), bounds: image.Rect(3, 5, 5, 7)}
	if !hasTransparency(generic) {
		t.Fatal("generic image alpha ignored")
	}
}

func TestThumbnailPreservesRatioAndDoesNotCrop(t *testing.T) {
	source := image.NewNRGBA(image.Rect(0, 0, 1600, 1200))
	fillRect(source, image.Rect(0, 0, 800, 600), color.NRGBA{R: 255, A: 255})
	fillRect(source, image.Rect(800, 0, 1600, 600), color.NRGBA{G: 255, A: 255})
	fillRect(source, image.Rect(0, 600, 800, 1200), color.NRGBA{B: 255, A: 255})
	fillRect(source, image.Rect(800, 600, 1600, 1200), color.NRGBA{R: 255, G: 255, A: 255})

	result, err := RenderThumbnail(encodePNG(t, source))
	if err != nil {
		t.Fatal(err)
	}
	assertThumbnail(t, result, ThumbnailJPEG, 320, 240)
	decoded, _, _ := image.Decode(bytes.NewReader(result.Data))
	assertDominant(t, decoded.At(10, 10), 'r')
	assertDominant(t, decoded.At(309, 10), 'g')
	assertDominant(t, decoded.At(10, 229), 'b')
	r, g, b, _ := decoded.At(309, 229).RGBA()
	if r < 0xc000 || g < 0xc000 || b > 0x4000 {
		t.Fatal("bottom-right quadrant was cropped or corrupted")
	}
}

func TestThumbnailRejectsInvalidInput(t *testing.T) {
	for _, test := range []struct {
		name string
		data []byte
	}{
		{"empty", nil},
		{"arbitrary", []byte("not an image")},
		{"truncated", encodePNG(t, image.NewNRGBA(image.Rect(0, 0, 2, 2)))[:40]},
		{"too_wide", pngHeader(4097, 1)},
		{"too_high", pngHeader(1, 4097)},
		{"too_many_pixels", pngHeader(4001, 4000)},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := RenderThumbnail(test.data); err == nil {
				t.Fatal("invalid source accepted")
			}
		})
	}
}

func TestThumbnailRenderingIsStructurallyDeterministic(t *testing.T) {
	source := encodeJPEG(t, 640, 480)
	first, err := RenderThumbnail(source)
	if err != nil {
		t.Fatal(err)
	}
	second, err := RenderThumbnail(source)
	if err != nil {
		t.Fatal(err)
	}
	if first.Format != second.Format || first.Width != second.Width || first.Height != second.Height || !bytes.Equal(first.Data, second.Data) {
		t.Fatal("identical input produced a different thumbnail")
	}
}

func BenchmarkRenderThumbnail(b *testing.B) {
	for _, size := range []int{1024, 1600, 3464} {
		b.Run(strconv.Itoa(size), func(b *testing.B) {
			source := encodeBenchmarkJPEG(b, size, size)
			b.ResetTimer()
			var last Thumbnail
			for range b.N {
				result, err := RenderThumbnail(source)
				if err != nil {
					b.Fatal(err)
				}
				last = result
			}
			b.ReportMetric(float64(len(source)), "input-B")
			b.ReportMetric(float64(len(last.Data)), "output-B")
			b.ReportMetric(float64(last.Width), "output-width-px")
			b.ReportMetric(float64(last.Height), "output-height-px")
		})
	}
}

type genericImage struct {
	image.Image
	bounds image.Rectangle
}

func (value genericImage) Bounds() image.Rectangle { return value.bounds }

func assertThumbnail(t *testing.T, result Thumbnail, format ThumbnailFormat, width, height int) {
	t.Helper()
	if result.Format != format || result.Width != width || result.Height != height {
		t.Fatalf("thumbnail = %s %dx%d, want %s %dx%d", result.Format, result.Width, result.Height, format, width, height)
	}
	configuration, decodedFormat, err := image.DecodeConfig(bytes.NewReader(result.Data))
	if err != nil || decodedFormat != string(format) || configuration.Width != width || configuration.Height != height {
		t.Fatalf("encoded thumbnail is invalid: format=%q config=%+v err=%v", decodedFormat, configuration, err)
	}
	if _, decodedFormat, err = image.Decode(bytes.NewReader(result.Data)); err != nil || decodedFormat != string(format) {
		t.Fatalf("thumbnail cannot be decoded completely: format=%q err=%v", decodedFormat, err)
	}
}

func assertDominant(t *testing.T, value color.Color, channel byte) {
	t.Helper()
	r, g, b, _ := value.RGBA()
	switch channel {
	case 'r':
		if r < 0xc000 || g > 0x4000 || b > 0x4000 {
			t.Fatal("red corner was cropped or corrupted")
		}
	case 'g':
		if g < 0xc000 || r > 0x4000 || b > 0x4000 {
			t.Fatal("green corner was cropped or corrupted")
		}
	case 'b':
		if b < 0xc000 || r > 0x4000 || g > 0x4000 {
			t.Fatal("blue corner was cropped or corrupted")
		}
	}
}

func encodeJPEG(t testing.TB, width, height int) []byte {
	t.Helper()
	value := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			value.SetNRGBA(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: uint8(x + y), A: 255})
		}
	}
	var output bytes.Buffer
	if err := jpeg.Encode(&output, value, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}

func encodeBenchmarkJPEG(b *testing.B, width, height int) []byte {
	b.Helper()
	return encodeJPEG(b, width, height)
}

func encodePNG(t testing.TB, value image.Image) []byte {
	t.Helper()
	var output bytes.Buffer
	if err := png.Encode(&output, value); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}

func fill(value drawImage, colour color.Color) {
	fillRect(value, value.Bounds(), colour)
}

type drawImage interface {
	image.Image
	Set(int, int, color.Color)
}

func fillRect(value drawImage, rectangle image.Rectangle, colour color.Color) {
	for y := rectangle.Min.Y; y < rectangle.Max.Y; y++ {
		for x := rectangle.Min.X; x < rectangle.Max.X; x++ {
			value.Set(x, y, colour)
		}
	}
}

func pngHeader(width, height uint32) []byte {
	result := append([]byte(nil), pngSignature...)
	payload := make([]byte, 13)
	binary.BigEndian.PutUint32(payload[0:4], width)
	binary.BigEndian.PutUint32(payload[4:8], height)
	payload[8], payload[9], payload[10], payload[11], payload[12] = 8, 6, 0, 0, 0
	chunk := append([]byte("IHDR"), payload...)
	length := make([]byte, 4)
	binary.BigEndian.PutUint32(length, uint32(len(payload)))
	result = append(result, length...)
	result = append(result, chunk...)
	checksum := make([]byte, 4)
	binary.BigEndian.PutUint32(checksum, crc32.ChecksumIEEE(chunk))
	return append(result, checksum...)
}

var pngSignature = []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}
