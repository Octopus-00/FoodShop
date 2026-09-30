package contactcaptcha

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/png"
	"io"
	"math/rand"
	"sync"
	"testing"
)

const validRenderCode = "2A7KQZ"

func TestRendererKeepsNoiseAndSlantWithinReadableBounds(t *testing.T) {
	if noiseLines < 2 || noiseLines > 3 {
		t.Fatalf("noiseLines=%d, want 2 or 3", noiseLines)
	}
	if noisePoints < 50 || noisePoints > 70 {
		t.Fatalf("noisePoints=%d, want approximately 60", noisePoints)
	}
	maximumSlantOffset := ((glyphHeight - 1) / 2) / 3
	if maximumSlantOffset > 1 {
		t.Fatalf("maximum slant offset=%d, want at most 1 pixel", maximumSlantOffset)
	}
}

func TestRendererProducesDecodableNonUniformPNGAtExactDimensions(t *testing.T) {
	renderer := deterministicRenderer(1)
	content, err := renderer.RenderPNG(validRenderCode)
	if err != nil {
		t.Fatal(err)
	}
	configuration, err := png.DecodeConfig(bytes.NewReader(content))
	if err != nil {
		t.Fatalf("decode config: %v", err)
	}
	if configuration.Width != ImageWidth || configuration.Height != ImageHeight {
		t.Fatalf("dimensions=%dx%d", configuration.Width, configuration.Height)
	}
	decoded, err := png.Decode(bytes.NewReader(content))
	if err != nil {
		t.Fatalf("decode PNG: %v", err)
	}
	colors := make(map[uint32]struct{})
	for y := decoded.Bounds().Min.Y; y < decoded.Bounds().Max.Y; y++ {
		for x := decoded.Bounds().Min.X; x < decoded.Bounds().Max.X; x++ {
			r, g, b, _ := decoded.At(x, y).RGBA()
			colors[r<<16|g<<8|b] = struct{}{}
		}
	}
	if len(colors) < 4 {
		t.Fatalf("uniform or insufficiently rendered image: %d colors", len(colors))
	}
}

func TestRendererSupportsEveryAllowedGlyph(t *testing.T) {
	renderer := deterministicRenderer(2)
	for _, character := range []byte(Alphabet) {
		glyph, exists := glyphs[character]
		if !exists || glyph == [glyphHeight]byte{} {
			t.Fatalf("glyph %q is missing or empty", character)
		}
		code := bytes.Repeat([]byte{character}, CodeLength)
		content, err := renderer.RenderPNG(string(code))
		if err != nil {
			t.Fatalf("glyph %q: %v", character, err)
		}
		if _, err := png.Decode(bytes.NewReader(content)); err != nil {
			t.Fatalf("glyph %q produced invalid PNG: %v", character, err)
		}
	}
}

func TestDefaultRendererCanVaryRepeatedRendering(t *testing.T) {
	renderer := NewRenderer()
	first, err := renderer.RenderPNG(validRenderCode)
	if err != nil {
		t.Fatal(err)
	}
	second, err := renderer.RenderPNG(validRenderCode)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(first, second) {
		t.Fatal("production renderer reused identical variations")
	}
}

func TestRendererRejectsInvalidLengthAndAlphabet(t *testing.T) {
	renderer := deterministicRenderer(3)
	for _, code := range []string{"", "2A7KQ", "2A7KQZZ", "2A7KQ0", "2A7KQO", "2A7KQz", "2A7K Q"} {
		if _, err := renderer.RenderPNG(code); !errors.Is(err, ErrInvalidCode) {
			t.Fatalf("code=%q error=%v", code, err)
		}
	}
}

func TestRendererUsesInjectedRandomSourceDeterministically(t *testing.T) {
	first, err := deterministicRenderer(2026).RenderPNG(validRenderCode)
	if err != nil {
		t.Fatal(err)
	}
	second, err := deterministicRenderer(2026).RenderPNG(validRenderCode)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("equal deterministic sources produced different PNGs")
	}
	different, err := deterministicRenderer(2027).RenderPNG(validRenderCode)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(first, different) {
		t.Fatal("different random variations produced identical PNGs")
	}
}

func TestRendererPropagatesRandomSourceFailure(t *testing.T) {
	renderer := newRenderer(failingReader{})
	content, err := renderer.RenderPNG(validRenderCode)
	if !errors.Is(err, ErrImageRandom) || content != nil {
		t.Fatalf("content=%v error=%v", content, err)
	}
}

func TestRendererPNGContainsNoTextMetadataOrClearCode(t *testing.T) {
	content, err := deterministicRenderer(4).RenderPNG(validRenderCode)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(content, []byte(validRenderCode)) {
		t.Fatal("clear code found in encoded PNG")
	}
	for _, chunk := range pngChunkTypes(t, content) {
		switch chunk {
		case "tEXt", "zTXt", "iTXt":
			t.Fatalf("text metadata chunk %s present", chunk)
		}
	}
}

func TestRendererConcurrentUseIsSafe(t *testing.T) {
	renderer := deterministicRenderer(5)
	var group sync.WaitGroup
	errorsFound := make(chan error, 32)
	for range 32 {
		group.Add(1)
		go func() {
			defer group.Done()
			content, err := renderer.RenderPNG(validRenderCode)
			if err == nil {
				_, _, err = image.Decode(bytes.NewReader(content))
			}
			errorsFound <- err
		}()
	}
	group.Wait()
	close(errorsFound)
	for err := range errorsFound {
		if err != nil {
			t.Fatal(err)
		}
	}
}

func deterministicRenderer(seed int64) *Renderer {
	return newRenderer(rand.New(rand.NewSource(seed)))
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func pngChunkTypes(t *testing.T, content []byte) []string {
	t.Helper()
	const signatureLength = 8
	if len(content) < signatureLength || !bytes.Equal(content[:signatureLength], []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatal("invalid PNG signature")
	}
	var result []string
	for offset := signatureLength; offset < len(content); {
		if len(content)-offset < 12 {
			t.Fatal("truncated PNG chunk")
		}
		length := int(binary.BigEndian.Uint32(content[offset : offset+4]))
		if length < 0 || length > len(content)-offset-12 {
			t.Fatal("invalid PNG chunk length")
		}
		chunkType := string(content[offset+4 : offset+8])
		result = append(result, chunkType)
		offset += 12 + length
		if chunkType == "IEND" {
			if offset != len(content) {
				t.Fatal("data after IEND")
			}
			return result
		}
	}
	t.Fatal("missing IEND")
	return nil
}
