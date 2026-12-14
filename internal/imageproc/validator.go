package imageproc

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/webp"
)

var (
	ErrEmptyFile          = errors.New("file is empty")
	ErrTooLarge           = errors.New("image exceeds maximum allowed size")
	ErrUnsupportedFormat  = errors.New("unsupported image format; allowed: PNG, JPEG, GIF, WebP")
	ErrDimensionsTooSmall = errors.New("image dimensions must be at least 10x10 pixels")
	ErrTooManyPixels      = errors.New("image resolution exceeds maximum allowed pixel count")
	ErrTooManyGIFFrames   = errors.New("animated GIF exceeds maximum allowed frame count or total pixels")
	ErrCorruptImage       = errors.New("image file is invalid or corrupted")
)

const (
	defaultMaxGIFFrames      = 200
	defaultMaxGIFTotalPixels = int64(80_000_000)
	thumbnailMaxDimension    = 480
)

// ProcessedImage contains validated, sanitized image bytes and metadata.
type ProcessedImage struct {
	Data      []byte
	ThumbData []byte
	Ext       string
	MimeType  string
	Width     int
	Height    int
}

// Validator validates and sanitizes uploaded images.
type Validator struct {
	MaxBytes          int64
	MinDimension      int
	MaxPixels         int64
	MaxGIFFrames      int
	MaxGIFTotalPixels int64
}

// Process validates size, format, dimensions, decodes the image, and strips metadata (EXIF/XMP).
func (v Validator) Process(raw []byte) (ProcessedImage, error) {
	if len(raw) == 0 {
		return ProcessedImage{}, ErrEmptyFile
	}
	if int64(len(raw)) > v.MaxBytes {
		return ProcessedImage{}, ErrTooLarge
	}

	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return ProcessedImage{}, ErrUnsupportedFormat
	}

	switch format {
	case "png", "jpeg", "gif", "webp":
	default:
		return ProcessedImage{}, ErrUnsupportedFormat
	}

	if cfg.Width < v.MinDimension || cfg.Height < v.MinDimension {
		return ProcessedImage{}, ErrDimensionsTooSmall
	}
	if int64(cfg.Width)*int64(cfg.Height) > v.MaxPixels {
		return ProcessedImage{}, ErrTooManyPixels
	}

	switch format {
	case "jpeg":
		return v.processJPEG(raw)
	case "png":
		return v.processPNG(raw)
	case "gif":
		return v.processGIF(raw)
	case "webp":
		return v.processWebP(raw, cfg.Width, cfg.Height)
	default:
		return ProcessedImage{}, ErrUnsupportedFormat
	}
}

func (v Validator) processJPEG(raw []byte) (ProcessedImage, error) {
	orientation := readJPEGOrientation(raw)
	img, err := jpeg.Decode(bytes.NewReader(raw))
	if err != nil {
		return ProcessedImage{}, ErrCorruptImage
	}

	img = applyOrientation(img, orientation)
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < v.MinDimension || h < v.MinDimension {
		return ProcessedImage{}, ErrDimensionsTooSmall
	}

	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 90}); err != nil {
		return ProcessedImage{}, fmt.Errorf("encode jpeg: %w", err)
	}
	if int64(out.Len()) > v.MaxBytes {
		out.Reset()
		if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 80}); err != nil {
			return ProcessedImage{}, fmt.Errorf("encode jpeg fallback: %w", err)
		}
		if int64(out.Len()) > v.MaxBytes {
			return ProcessedImage{}, ErrTooLarge
		}
	}

	return ProcessedImage{
		Data:      out.Bytes(),
		ThumbData: makeThumbnail(img, thumbnailMaxDimension),
		Ext:       "jpg",
		MimeType:  "image/jpeg",
		Width:     w,
		Height:    h,
	}, nil
}

func (v Validator) processPNG(raw []byte) (ProcessedImage, error) {
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return ProcessedImage{}, ErrCorruptImage
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < v.MinDimension || h < v.MinDimension {
		return ProcessedImage{}, ErrDimensionsTooSmall
	}

	var out bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.DefaultCompression}
	if err := enc.Encode(&out, img); err != nil {
		return ProcessedImage{}, fmt.Errorf("encode png: %w", err)
	}
	if int64(out.Len()) > v.MaxBytes {
		out.Reset()
		encBest := png.Encoder{CompressionLevel: png.BestCompression}
		if err := encBest.Encode(&out, img); err != nil {
			return ProcessedImage{}, fmt.Errorf("encode png best: %w", err)
		}
		if int64(out.Len()) > v.MaxBytes {
			return ProcessedImage{}, ErrTooLarge
		}
	}

	return ProcessedImage{
		Data:      out.Bytes(),
		ThumbData: makeThumbnail(img, thumbnailMaxDimension),
		Ext:       "png",
		MimeType:  "image/png",
		Width:     w,
		Height:    h,
	}, nil
}

func (v Validator) processGIF(raw []byte) (ProcessedImage, error) {
	maxFrames := v.MaxGIFFrames
	if maxFrames <= 0 {
		maxFrames = defaultMaxGIFFrames
	}
	maxTotalPixels := v.MaxGIFTotalPixels
	if maxTotalPixels <= 0 {
		maxTotalPixels = defaultMaxGIFTotalPixels
	}
	if err := checkGIFBounds(raw, maxFrames, maxTotalPixels); err != nil {
		return ProcessedImage{}, err
	}

	g, err := gif.DecodeAll(bytes.NewReader(raw))
	if err != nil || len(g.Image) == 0 {
		return ProcessedImage{}, ErrCorruptImage
	}
	if len(g.Image) > maxFrames {
		return ProcessedImage{}, ErrTooManyGIFFrames
	}
	w, h := g.Config.Width, g.Config.Height
	if w == 0 || h == 0 {
		b := g.Image[0].Bounds()
		w, h = b.Dx(), b.Dy()
	}
	if w < v.MinDimension || h < v.MinDimension {
		return ProcessedImage{}, ErrDimensionsTooSmall
	}

	var out bytes.Buffer
	if err := gif.EncodeAll(&out, g); err != nil {
		return ProcessedImage{}, fmt.Errorf("encode gif: %w", err)
	}
	if int64(out.Len()) > v.MaxBytes {
		return ProcessedImage{}, ErrTooLarge
	}

	return ProcessedImage{
		Data:      out.Bytes(),
		ThumbData: makeThumbnail(g.Image[0], thumbnailMaxDimension),
		Ext:       "gif",
		MimeType:  "image/gif",
		Width:     w,
		Height:    h,
	}, nil
}

// checkGIFBounds scans GIF block headers without decompressing LZW data
// to guard against multi-frame GIF decompression bombs before gif.DecodeAll.
func checkGIFBounds(data []byte, maxFrames int, maxTotalPixels int64) error {
	if len(data) < 13 || (string(data[:6]) != "GIF87a" && string(data[:6]) != "GIF89a") {
		return ErrCorruptImage
	}

	canvasW := int64(binary.LittleEndian.Uint16(data[6:8]))
	canvasH := int64(binary.LittleEndian.Uint16(data[8:10]))
	packed := data[10]
	pos := 13

	if packed&0x80 != 0 {
		gctSize := 3 * (1 << ((packed & 0x07) + 1))
		pos += gctSize
		if pos > len(data) {
			return ErrCorruptImage
		}
	}

	frames := 0
	var totalPixels int64

	for pos < len(data) {
		switch data[pos] {
		case 0x3B: // Trailer
			if frames == 0 {
				return ErrCorruptImage
			}
			return nil
		case 0x2C: // Image Descriptor
			if pos+10 > len(data) {
				return ErrCorruptImage
			}
			fw := int64(binary.LittleEndian.Uint16(data[pos+5 : pos+7]))
			fh := int64(binary.LittleEndian.Uint16(data[pos+7 : pos+9]))
			imgPacked := data[pos+9]
			pos += 10

			frames++
			if frames > maxFrames {
				return ErrTooManyGIFFrames
			}
			framePixels := fw * fh
			canvasPixels := canvasW * canvasH
			if canvasPixels > framePixels {
				framePixels = canvasPixels
			}
			totalPixels += framePixels
			if totalPixels > maxTotalPixels {
				return ErrTooManyGIFFrames
			}

			if imgPacked&0x80 != 0 {
				lctSize := 3 * (1 << ((imgPacked & 0x07) + 1))
				pos += lctSize
				if pos > len(data) {
					return ErrCorruptImage
				}
			}
			// Skip LZW minimum code size byte
			pos++
			if pos > len(data) {
				return ErrCorruptImage
			}
			nextPos, ok := skipGIFSubBlocks(data, pos)
			if !ok {
				return ErrCorruptImage
			}
			pos = nextPos
		case 0x21: // Extension Introducer
			pos += 2 // introducer + label
			if pos > len(data) {
				return ErrCorruptImage
			}
			nextPos, ok := skipGIFSubBlocks(data, pos)
			if !ok {
				return ErrCorruptImage
			}
			pos = nextPos
		case 0x00: // Tolerate stray padding bytes
			pos++
		default:
			return ErrCorruptImage
		}
	}

	if frames == 0 {
		return ErrCorruptImage
	}
	return nil
}

func skipGIFSubBlocks(data []byte, pos int) (int, bool) {
	for pos < len(data) {
		blockSize := int(data[pos])
		pos++
		if blockSize == 0 {
			return pos, true
		}
		pos += blockSize
		if pos > len(data) {
			return pos, false
		}
	}
	return pos, false
}

func (v Validator) processWebP(raw []byte, width, height int) (ProcessedImage, error) {
	// Full decode validates image integrity and lets us build a thumbnail.
	img, err := webp.Decode(bytes.NewReader(raw))
	if err != nil {
		return ProcessedImage{}, ErrCorruptImage
	}

	cleaned, err := stripWebPMetadata(raw)
	if err != nil {
		return ProcessedImage{}, ErrCorruptImage
	}
	if _, err := webp.DecodeConfig(bytes.NewReader(cleaned)); err != nil {
		return ProcessedImage{}, ErrCorruptImage
	}

	return ProcessedImage{
		Data:      cleaned,
		ThumbData: makeThumbnail(img, thumbnailMaxDimension),
		Ext:       "webp",
		MimeType:  "image/webp",
		Width:     width,
		Height:    height,
	}, nil
}

// makeThumbnail generates a lightweight JPEG thumbnail bounded to maxDim on its longest side.
func makeThumbnail(src image.Image, maxDim int) []byte {
	if src == nil || maxDim <= 0 {
		return nil
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil
	}

	tw, th := w, h
	if w > maxDim || h > maxDim {
		if w >= h {
			tw = maxDim
			th = h * maxDim / w
		} else {
			th = maxDim
			tw = w * maxDim / h
		}
		if tw < 1 {
			tw = 1
		}
		if th < 1 {
			th = 1
		}
	}

	dst := image.NewRGBA(image.Rect(0, 0, tw, th))
	// Composite onto a neutral dark-friendly white/light background for transparent PNG/GIF/WebP.
	xdraw.Draw(dst, dst.Bounds(), &image.Uniform{C: color.White}, image.Point{}, xdraw.Src)
	xdraw.BiLinear.Scale(dst, dst.Bounds(), src, b, xdraw.Over, nil)

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 80}); err != nil {
		return nil
	}
	return buf.Bytes()
}

// stripWebPMetadata removes EXIF and XMP chunks from a RIFF WebP container
// and clears the corresponding flags in the VP8X chunk if present.
// It fails closed on malformed or truncated RIFF structures so metadata is never silently retained.
func stripWebPMetadata(data []byte) ([]byte, error) {
	if len(data) < 12 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return nil, ErrCorruptImage
	}

	var out bytes.Buffer
	out.WriteString("RIFF")
	out.Write([]byte{0, 0, 0, 0}) // placeholder for RIFF payload size
	out.WriteString("WEBP")

	offset := 12
	for offset < len(data) {
		if offset+8 > len(data) {
			return nil, ErrCorruptImage
		}
		chunkID := string(data[offset : offset+4])
		chunkSize := int(binary.LittleEndian.Uint32(data[offset+4 : offset+8]))
		if chunkSize < 0 || offset+8+chunkSize > len(data) {
			return nil, ErrCorruptImage
		}
		paddedSize := chunkSize + (chunkSize & 1)

		payload := data[offset+8 : offset+8+chunkSize]
		if chunkID == "EXIF" || chunkID == "XMP " {
			offset += 8 + paddedSize
			continue
		}

		if chunkID == "VP8X" && len(payload) >= 1 {
			vp8xCopy := make([]byte, len(payload))
			copy(vp8xCopy, payload)
			// Clear EXIF (bit 3 = 0x08) and XMP (bit 2 = 0x04) flags.
			vp8xCopy[0] &^= 0x08 | 0x04
			payload = vp8xCopy
		}

		out.WriteString(chunkID)
		var sz [4]byte
		binary.LittleEndian.PutUint32(sz[:], uint32(len(payload)))
		out.Write(sz[:])
		out.Write(payload)
		if len(payload)%2 == 1 {
			out.WriteByte(0)
		}

		offset += 8 + paddedSize
	}

	res := out.Bytes()
	if len(res) < 12 {
		return nil, ErrCorruptImage
	}
	binary.LittleEndian.PutUint32(res[4:8], uint32(len(res)-8))
	return res, nil
}

// readJPEGOrientation extracts the EXIF Orientation tag (1..8) from JPEG APP1 data.
// Returns 1 if not present or unreadable.
func readJPEGOrientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return 1
	}
	i := 2
	for i+4 <= len(data) {
		if data[i] != 0xFF {
			return 1
		}
		marker := data[i+1]
		if marker == 0xDA || marker == 0xD9 { // SOS or EOI
			return 1
		}
		segLen := int(binary.BigEndian.Uint16(data[i+2 : i+4]))
		if segLen < 2 || i+2+segLen > len(data) {
			return 1
		}
		if marker == 0xE1 { // APP1
			seg := data[i+4 : i+2+segLen]
			if len(seg) > 14 && string(seg[:6]) == "Exif\x00\x00" {
				if orient := parseTIFFOrientation(seg[6:]); orient >= 1 && orient <= 8 {
					return orient
				}
			}
		}
		i += 2 + segLen
	}
	return 1
}

func parseTIFFOrientation(tiff []byte) int {
	if len(tiff) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	if order.Uint16(tiff[2:4]) != 42 {
		return 1
	}
	ifdOffset := int(order.Uint32(tiff[4:8]))
	if ifdOffset < 8 || ifdOffset+2 > len(tiff) {
		return 1
	}
	numEntries := int(order.Uint16(tiff[ifdOffset : ifdOffset+2]))
	for n := 0; n < numEntries; n++ {
		entryPos := ifdOffset + 2 + n*12
		if entryPos+12 > len(tiff) {
			break
		}
		tag := order.Uint16(tiff[entryPos : entryPos+2])
		if tag == 0x0112 { // Orientation
			return int(order.Uint16(tiff[entryPos+8 : entryPos+10]))
		}
	}
	return 1
}

func applyOrientation(src image.Image, orient int) image.Image {
	if orient <= 1 || orient > 8 {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()

	var dst *image.NRGBA
	switch orient {
	case 5, 6, 7, 8:
		dst = image.NewNRGBA(image.Rect(0, 0, h, w))
	default:
		dst = image.NewNRGBA(image.Rect(0, 0, w, h))
	}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := src.At(b.Min.X+x, b.Min.Y+y)
			switch orient {
			case 2: // Flip horizontal
				dst.Set(w-1-x, y, c)
			case 3: // Rotate 180
				dst.Set(w-1-x, h-1-y, c)
			case 4: // Flip vertical
				dst.Set(x, h-1-y, c)
			case 5: // Transpose
				dst.Set(y, x, c)
			case 6: // Rotate 90 CW
				dst.Set(h-1-y, x, c)
			case 7: // Transverse
				dst.Set(h-1-y, w-1-x, c)
			case 8: // Rotate 270 CW
				dst.Set(y, w-1-x, c)
			}
		}
	}
	return dst
}
