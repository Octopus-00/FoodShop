// Package productimage fournit les transformations d'images produit pures,
// sans dépendance au stockage, à HTTP ou à PostgreSQL.
package productimage

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"image/png"

	"golang.org/x/image/draw"
)

const (
	ThumbnailMaxDimension = 320
	ThumbnailJPEGQuality  = 75

	maxSourceWidth  = 4096
	maxSourceHeight = 4096
	maxSourcePixels = 16_000_000
)

// ThumbnailFormat décrit le format réellement encodé dans Data.
type ThumbnailFormat string

const (
	ThumbnailJPEG ThumbnailFormat = "jpeg"
	ThumbnailPNG  ThumbnailFormat = "png"
)

// Thumbnail contient exclusivement le résultat en mémoire du renderer.
type Thumbnail struct {
	Data   []byte
	Format ThumbnailFormat
	Width  int
	Height int
}

// RenderThumbnail décode une image JPEG ou PNG déjà validée par la frontière
// d'upload, la réduit sans crop ni agrandissement, puis la réencode. Les limites
// source sont néanmoins revérifiées avant le décodage complet afin que ce
// composant reste sûr lorsqu'il sera réutilisé par un backfill.
//
// Le traitement est synchrone, borné et sans parallélisme interne. Un contexte
// n'apporterait pas d'annulation effective au scaler ; les futurs orchestrateurs
// contrôlent donc l'annulation entre deux appels. À la limite actuelle, le pic
// est d'environ 70 MiB : jusqu'à 64 MiB décodés, la source de 5 MiB et moins de
// 1 MiB pour la miniature et son encodage.
func RenderThumbnail(source []byte) (Thumbnail, error) {
	if len(source) == 0 {
		return Thumbnail{}, errors.New("thumbnail source is empty")
	}
	configuration, format, err := image.DecodeConfig(bytes.NewReader(source))
	if err != nil || (format != "jpeg" && format != "png") {
		return Thumbnail{}, errors.New("thumbnail source must be a valid JPEG or PNG")
	}
	if err := validateSourceDimensions(configuration.Width, configuration.Height); err != nil {
		return Thumbnail{}, err
	}

	decoded, decodedFormat, err := image.Decode(bytes.NewReader(source))
	if err != nil || decodedFormat != format {
		return Thumbnail{}, errors.New("thumbnail source must be a complete JPEG or PNG")
	}
	width, height := thumbnailDimensions(configuration.Width, configuration.Height)
	resized := image.NewNRGBA(image.Rect(0, 0, width, height))
	draw.CatmullRom.Scale(resized, resized.Bounds(), decoded, decoded.Bounds(), draw.Src, nil)

	result := Thumbnail{Width: width, Height: height}
	var output bytes.Buffer
	if format == "png" && hasTransparency(decoded) {
		result.Format = ThumbnailPNG
		err = png.Encode(&output, resized)
	} else {
		result.Format = ThumbnailJPEG
		err = jpeg.Encode(&output, resized, &jpeg.Options{Quality: ThumbnailJPEGQuality})
	}
	if err != nil {
		return Thumbnail{}, errors.New("encode thumbnail")
	}
	result.Data = output.Bytes()
	return result, nil
}

func validateSourceDimensions(width, height int) error {
	if width <= 0 || height <= 0 || width > maxSourceWidth || height > maxSourceHeight || width > maxSourcePixels/height {
		return errors.New("thumbnail source dimensions exceed limits")
	}
	return nil
}

func thumbnailDimensions(width, height int) (int, int) {
	if width <= ThumbnailMaxDimension && height <= ThumbnailMaxDimension {
		return width, height
	}
	if width >= height {
		return ThumbnailMaxDimension, max(1, int(int64(height)*ThumbnailMaxDimension/int64(width)))
	}
	return max(1, int(int64(width)*ThumbnailMaxDimension/int64(height))), ThumbnailMaxDimension
}

func hasTransparency(source image.Image) bool {
	if opaque, ok := source.(interface{ Opaque() bool }); ok {
		return !opaque.Opaque()
	}
	bounds := source.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			_, _, _, alpha := source.At(x, y).RGBA()
			if alpha != 0xffff {
				return true
			}
		}
	}
	return false
}
