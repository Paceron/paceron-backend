package services

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Mitad izquierda roja y mitad derecha azul: alcanza para ver si se giró.
func twoTone(w, h int, alpha uint8) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.NRGBA{R: 255, A: alpha}
			if x >= w/2 {
				c = color.NRGBA{B: 255, A: alpha}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func asJPEG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}))
	return buf.Bytes()
}

func withOrientation(data []byte, orientation uint16) []byte {
	tiff := []byte("II*\x00\x08\x00\x00\x00\x01\x00")
	tiff = binary.LittleEndian.AppendUint16(tiff, 0x0112)
	tiff = binary.LittleEndian.AppendUint16(tiff, 3)
	tiff = binary.LittleEndian.AppendUint32(tiff, 1)
	tiff = binary.LittleEndian.AppendUint16(tiff, orientation)
	tiff = append(tiff, 0, 0, 0, 0, 0, 0)
	seg := append([]byte("Exif\x00\x00"), tiff...)
	out := []byte{0xFF, 0xD8, 0xFF, 0xE1}
	out = binary.BigEndian.AppendUint16(out, uint16(len(seg)+2))
	out = append(out, seg...)
	return append(out, data[2:]...)
}

func TestOptimizePhoto_ShrinksKeepingTheRatio(t *testing.T) {
	out, contentType, ext, err := OptimizePhoto(asJPEG(t, twoTone(2000, 1000, 255)))
	require.NoError(t, err)
	assert.Equal(t, "image/jpeg", contentType)
	assert.Equal(t, "jpg", ext)
	cfg, _, err := image.DecodeConfig(bytes.NewReader(out))
	require.NoError(t, err)
	assert.Equal(t, maxMediaSide, cfg.Width)
	assert.Equal(t, maxMediaSide/2, cfg.Height)
}

func TestOptimizePhoto_NeverEnlarges(t *testing.T) {
	out, _, _, err := OptimizePhoto(asJPEG(t, twoTone(80, 40, 255)))
	require.NoError(t, err)
	cfg, _, err := image.DecodeConfig(bytes.NewReader(out))
	require.NoError(t, err)
	assert.Equal(t, 80, cfg.Width)
}

func TestOptimizePhoto_KeepsTransparencyAsPNG(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, twoTone(60, 60, 120)))
	_, contentType, ext, err := OptimizePhoto(buf.Bytes())
	require.NoError(t, err)
	assert.Equal(t, "image/png", contentType)
	assert.Equal(t, "png", ext)
}

func TestOptimizePhoto_AppliesPhoneRotation(t *testing.T) {
	// 6 = girar 90° a la derecha: lo que estaba a la izquierda queda arriba.
	out, _, _, err := OptimizePhoto(withOrientation(asJPEG(t, twoTone(200, 100, 255)), 6))
	require.NoError(t, err)
	img, err := jpeg.Decode(bytes.NewReader(out))
	require.NoError(t, err)
	require.Equal(t, image.Pt(100, 200), img.Bounds().Size())
	r, _, b, _ := img.At(50, 20).RGBA()
	assert.Greater(t, r, b, "arriba, rojo")
	r, _, b, _ = img.At(50, 180).RGBA()
	assert.Greater(t, b, r, "abajo, azul")
}

func TestOptimizePhoto_RejectsWhatItCannotRead(t *testing.T) {
	_, _, _, err := OptimizePhoto([]byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 1, 2})
	assert.ErrorIs(t, err, ErrPhotoUnreadable)
}
