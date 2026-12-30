package services

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // registra el decoder de WEBP
)

const (
	// maxMediaSide alcanza para verla a pantalla completa en un teléfono. Las
	// fotos se muestran casi siempre a menos de 100 px.
	maxMediaSide     = 720
	mediaJPEGQuality = 82
	// maxMediaPixels evita que un archivo chico y muy comprimido reserve
	// gigabytes al abrirse.
	maxMediaPixels = 50_000_000
)

var ErrPhotoUnreadable = errors.New("no pudimos leer la imagen, probá con otra")

// OptimizePhoto endereza la foto según su EXIF, la achica a maxMediaSide y la
// recomprime. Con transparencia sale en PNG (íconos de equipo); si no, en JPEG.
// De paso descarta los metadatos, que en un teléfono incluyen la ubicación.
func OptimizePhoto(content []byte) (out []byte, contentType, ext string, err error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(content))
	if err != nil {
		return nil, "", "", ErrPhotoUnreadable
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > maxMediaPixels {
		return nil, "", "", ErrPhotoUnreadable
	}
	src, _, err := image.Decode(bytes.NewReader(content))
	if err != nil {
		return nil, "", "", ErrPhotoUnreadable
	}

	resized := orient(shrink(src), jpegOrientation(content))

	var buf bytes.Buffer
	if !resized.Opaque() {
		if err := png.Encode(&buf, resized); err != nil {
			return nil, "", "", ErrPhotoUnreadable
		}
		return buf.Bytes(), "image/png", "png", nil
	}
	if err := jpeg.Encode(&buf, resized, &jpeg.Options{Quality: mediaJPEGQuality}); err != nil {
		return nil, "", "", ErrPhotoUnreadable
	}
	return buf.Bytes(), "image/jpeg", "jpg", nil
}

// shrink copia la imagen a RGBA, achicándola si algún lado pasa el máximo.
// Nunca agranda.
func shrink(src image.Image) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if longest := max(w, h); longest > maxMediaSide {
		w = max(1, w*maxMediaSide/longest)
		h = max(1, h*maxMediaSide/longest)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
	return dst
}

// orient aplica la orientación EXIF (1 a 8). Se hace después de achicar: mueve
// muchos menos píxeles.
func orient(src *image.RGBA, orientation int) *image.RGBA {
	if orientation < 2 || orientation > 8 {
		return src
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dw, dh := w, h
	if orientation >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := range h {
		for x := range w {
			dx, dy := x, y
			switch orientation {
			case 2:
				dx = w - 1 - x
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dy = h - 1 - y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			dst.SetRGBA(dx, dy, src.At(x, y).(color.RGBA))
		}
	}
	return dst
}

// jpegOrientation lee la etiqueta de orientación del bloque EXIF de un JPEG.
// Los teléfonos guardan la foto acostada y anotan acá cómo girarla; al
// recomprimir se pierde, así que hay que aplicarla antes. Ante cualquier duda
// devuelve 1 (sin girar).
func jpegOrientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return 1
	}
	for i := 2; i+4 <= len(data) && data[i] == 0xFF; {
		marker := data[i+1]
		size := int(binary.BigEndian.Uint16(data[i+2:]))
		end := i + 2 + size
		if marker == 0xDA || size < 2 || end > len(data) {
			return 1
		}
		if marker == 0xE1 {
			if o := exifOrientation(data[i+4 : end]); o != 0 {
				return o
			}
		}
		i = end
	}
	return 1
}

func exifOrientation(seg []byte) int {
	if len(seg) < 14 || string(seg[:6]) != "Exif\x00\x00" {
		return 0
	}
	tiff := seg[6:]
	var order binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 0
	}
	offset := int(order.Uint32(tiff[4:]))
	if offset < 8 || offset+2 > len(tiff) {
		return 0
	}
	count := int(order.Uint16(tiff[offset:]))
	for n := range count {
		entry := offset + 2 + n*12
		if entry+12 > len(tiff) {
			return 0
		}
		if order.Uint16(tiff[entry:]) == 0x0112 {
			if v := int(order.Uint16(tiff[entry+8:])); v >= 1 && v <= 8 {
				return v
			}
			return 0
		}
	}
	return 0
}
