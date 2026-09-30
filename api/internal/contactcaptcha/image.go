package contactcaptcha

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"strings"
	"sync"
)

const (
	ImageWidth  = 240
	ImageHeight = 88
	glyphWidth  = 5
	glyphHeight = 7
	glyphScaleX = 5
	glyphScaleY = 7
	cellWidth   = 36
	leftMargin  = 12
	noiseLines  = 2
	noisePoints = 60
)

var (
	ErrInvalidCode = errors.New("invalid contact captcha code")
	ErrImageRandom = errors.New("contact captcha image random generation failed")
)

var glyphs = map[byte][glyphHeight]byte{
	'2': {0b01110, 0b10001, 0b00001, 0b00010, 0b00100, 0b01000, 0b11111},
	'3': {0b11110, 0b00001, 0b00001, 0b01110, 0b00001, 0b00001, 0b11110},
	'4': {0b00010, 0b00110, 0b01010, 0b10010, 0b11111, 0b00010, 0b00010},
	'5': {0b11111, 0b10000, 0b10000, 0b11110, 0b00001, 0b00001, 0b11110},
	'6': {0b01110, 0b10000, 0b10000, 0b11110, 0b10001, 0b10001, 0b01110},
	'7': {0b11111, 0b00001, 0b00010, 0b00100, 0b01000, 0b01000, 0b01000},
	'8': {0b01110, 0b10001, 0b10001, 0b01110, 0b10001, 0b10001, 0b01110},
	'9': {0b01110, 0b10001, 0b10001, 0b01111, 0b00001, 0b00001, 0b01110},
	'A': {0b01110, 0b10001, 0b10001, 0b11111, 0b10001, 0b10001, 0b10001},
	'B': {0b11110, 0b10001, 0b10001, 0b11110, 0b10001, 0b10001, 0b11110},
	'C': {0b01111, 0b10000, 0b10000, 0b10000, 0b10000, 0b10000, 0b01111},
	'D': {0b11110, 0b10001, 0b10001, 0b10001, 0b10001, 0b10001, 0b11110},
	'E': {0b11111, 0b10000, 0b10000, 0b11110, 0b10000, 0b10000, 0b11111},
	'F': {0b11111, 0b10000, 0b10000, 0b11110, 0b10000, 0b10000, 0b10000},
	'G': {0b01111, 0b10000, 0b10000, 0b10111, 0b10001, 0b10001, 0b01111},
	'H': {0b10001, 0b10001, 0b10001, 0b11111, 0b10001, 0b10001, 0b10001},
	'J': {0b00111, 0b00010, 0b00010, 0b00010, 0b00010, 0b10010, 0b01100},
	'K': {0b10001, 0b10010, 0b10100, 0b11000, 0b10100, 0b10010, 0b10001},
	'L': {0b10000, 0b10000, 0b10000, 0b10000, 0b10000, 0b10000, 0b11111},
	'M': {0b10001, 0b11011, 0b10101, 0b10101, 0b10001, 0b10001, 0b10001},
	'N': {0b10001, 0b11001, 0b11001, 0b10101, 0b10011, 0b10011, 0b10001},
	'P': {0b11110, 0b10001, 0b10001, 0b11110, 0b10000, 0b10000, 0b10000},
	'Q': {0b01110, 0b10001, 0b10001, 0b10001, 0b10101, 0b10010, 0b01101},
	'R': {0b11110, 0b10001, 0b10001, 0b11110, 0b10100, 0b10010, 0b10001},
	'S': {0b01111, 0b10000, 0b10000, 0b01110, 0b00001, 0b00001, 0b11110},
	'T': {0b11111, 0b00100, 0b00100, 0b00100, 0b00100, 0b00100, 0b00100},
	'U': {0b10001, 0b10001, 0b10001, 0b10001, 0b10001, 0b10001, 0b01110},
	'V': {0b10001, 0b10001, 0b10001, 0b10001, 0b10001, 0b01010, 0b00100},
	'W': {0b10001, 0b10001, 0b10001, 0b10101, 0b10101, 0b11011, 0b10001},
	'X': {0b10001, 0b10001, 0b01010, 0b00100, 0b01010, 0b10001, 0b10001},
	'Y': {0b10001, 0b10001, 0b01010, 0b00100, 0b00100, 0b00100, 0b00100},
	'Z': {0b11111, 0b00001, 0b00010, 0b00100, 0b01000, 0b10000, 0b11111},
}

var (
	backgroundColor = color.RGBA{R: 247, G: 245, B: 236, A: 255}
	noiseColors     = []color.RGBA{
		{R: 178, G: 196, B: 182, A: 255},
		{R: 194, G: 183, B: 166, A: 255},
		{R: 174, G: 187, B: 199, A: 255},
	}
	glyphColors = []color.RGBA{
		{R: 26, G: 59, B: 43, A: 255},
		{R: 35, G: 48, B: 73, A: 255},
		{R: 79, G: 39, B: 54, A: 255},
	}
)

// Renderer creates self-contained PNG bytes. It stores only the random source;
// the clear code exists solely for the duration of RenderPNG.
type Renderer struct {
	mu     sync.Mutex
	random io.Reader
}

func NewRenderer() *Renderer {
	return newRenderer(rand.Reader)
}

func newRenderer(random io.Reader) *Renderer {
	return &Renderer{random: random}
}

func (r *Renderer) RenderPNG(code string) ([]byte, error) {
	if err := validateRenderCode(code); err != nil {
		return nil, err
	}
	if r == nil || r.random == nil {
		return nil, fmt.Errorf("%w: unavailable source", ErrImageRandom)
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	canvas := image.NewRGBA(image.Rect(0, 0, ImageWidth, ImageHeight))
	draw.Draw(canvas, canvas.Bounds(), &image.Uniform{C: backgroundColor}, image.Point{}, draw.Src)
	if err := r.drawNoise(canvas); err != nil {
		return nil, err
	}
	if err := r.drawCode(canvas, code); err != nil {
		return nil, err
	}

	var output bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := encoder.Encode(&output, canvas); err != nil {
		return nil, errors.New("contact captcha PNG encoding failed")
	}
	return output.Bytes(), nil
}

func validateRenderCode(code string) error {
	if len(code) != CodeLength {
		return ErrInvalidCode
	}
	for index := range len(code) {
		if !strings.ContainsRune(Alphabet, rune(code[index])) {
			return ErrInvalidCode
		}
	}
	return nil
}

func (r *Renderer) drawNoise(canvas *image.RGBA) error {
	for range noiseLines {
		x0, err := r.randomInt(ImageWidth)
		if err != nil {
			return err
		}
		y0, err := r.randomInt(ImageHeight)
		if err != nil {
			return err
		}
		x1, err := r.randomInt(ImageWidth)
		if err != nil {
			return err
		}
		y1, err := r.randomInt(ImageHeight)
		if err != nil {
			return err
		}
		colorIndex, err := r.randomInt(len(noiseColors))
		if err != nil {
			return err
		}
		drawLine(canvas, x0, y0, x1, y1, noiseColors[colorIndex])
	}
	for range noisePoints {
		x, err := r.randomInt(ImageWidth)
		if err != nil {
			return err
		}
		y, err := r.randomInt(ImageHeight)
		if err != nil {
			return err
		}
		colorIndex, err := r.randomInt(len(noiseColors))
		if err != nil {
			return err
		}
		canvas.SetRGBA(x, y, noiseColors[colorIndex])
	}
	return nil
}

func (r *Renderer) drawCode(canvas *image.RGBA, code string) error {
	for characterIndex := range len(code) {
		xJitter, err := r.randomInt(5)
		if err != nil {
			return err
		}
		yJitter, err := r.randomInt(7)
		if err != nil {
			return err
		}
		slant, err := r.randomInt(3)
		if err != nil {
			return err
		}
		colorIndex, err := r.randomInt(len(glyphColors))
		if err != nil {
			return err
		}
		baseX := leftMargin + characterIndex*cellWidth + (cellWidth-glyphWidth*glyphScaleX)/2 + xJitter - 2
		baseY := (ImageHeight-glyphHeight*glyphScaleY)/2 + yJitter - 3
		drawGlyph(canvas, glyphs[code[characterIndex]], baseX, baseY, slant-1, glyphColors[colorIndex])
	}
	return nil
}

func (r *Renderer) randomInt(maximum int) (int, error) {
	if maximum <= 0 || maximum > 256 {
		return 0, fmt.Errorf("%w: invalid bound", ErrImageRandom)
	}
	limit := 256 - 256%maximum
	var value [1]byte
	for {
		if _, err := io.ReadFull(r.random, value[:]); err != nil {
			return 0, fmt.Errorf("%w: %v", ErrImageRandom, err)
		}
		if int(value[0]) < limit {
			return int(value[0]) % maximum, nil
		}
	}
}

func drawGlyph(canvas *image.RGBA, glyph [glyphHeight]byte, originX, originY, slant int, ink color.RGBA) {
	for row, bits := range glyph {
		rowOffset := (row - glyphHeight/2) * slant / 3
		for column := 0; column < glyphWidth; column++ {
			if bits&(1<<uint(glyphWidth-1-column)) == 0 {
				continue
			}
			rectangle := image.Rect(
				originX+column*glyphScaleX+rowOffset,
				originY+row*glyphScaleY,
				originX+(column+1)*glyphScaleX+rowOffset-1,
				originY+(row+1)*glyphScaleY-1,
			)
			draw.Draw(canvas, rectangle, &image.Uniform{C: ink}, image.Point{}, draw.Src)
		}
	}
}

func drawLine(canvas *image.RGBA, x0, y0, x1, y1 int, ink color.RGBA) {
	deltaX := absolute(x1 - x0)
	stepX := -1
	if x0 < x1 {
		stepX = 1
	}
	deltaY := -absolute(y1 - y0)
	stepY := -1
	if y0 < y1 {
		stepY = 1
	}
	err := deltaX + deltaY
	for {
		canvas.SetRGBA(x0, y0, ink)
		if x0 == x1 && y0 == y1 {
			return
		}
		doubled := 2 * err
		if doubled >= deltaY {
			err += deltaY
			x0 += stepX
		}
		if doubled <= deltaX {
			err += deltaX
			y0 += stepY
		}
	}
}

func absolute(value int) int {
	if value < 0 {
		return -value
	}
	return value
}
