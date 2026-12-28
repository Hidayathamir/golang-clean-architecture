package imagekit

import (
	"bytes"
	"encoding/binary"
	"image"

	// The reason these blank imports exist is because each one registers a decoder that image.DecodeConfig needs.
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
)

// DetectType returns the media type of a JPEG, PNG, GIF or WebP file, or ""
// when the header is invalid, a dimension is zero, or the image data is missing
// or cut short. It does not decode the pixels, so damaged pixel data passes.
func DetectType(data []byte) string {
	if isWebP(data) {
		return "image/webp"
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || !isComplete(data, format) {
		return ""
	}
	return "image/" + format
}

func isComplete(data []byte, format string) bool {
	switch format {
	case "jpeg":
		return isJPEGComplete(data)
	case "png":
		pixels := bytes.Index(data, []byte("IDAT"))
		return pixels >= 0 && bytes.LastIndex(data, []byte("IEND\xae\x42\x60\x82")) > pixels
	case "gif":
		return isGIFComplete(data)
	default:
		return false
	}
}

// isJPEGComplete walks the segments to the first scan of the main image, so an
// embedded thumbnail or data appended after the image cannot mislead it.
func isJPEGComplete(data []byte) bool {
	const (
		startOfScan = 0xda
		endOfImage  = 0xd9
	)
	for pos := 2; pos+4 <= len(data); {
		if data[pos] != 0xff {
			// The reason stray bytes are skipped is because some cameras pad between segments and decoders accept that.
			pos++
			continue
		}
		marker := data[pos+1]
		switch {
		case marker == 0xff:
			pos++
		case marker == startOfScan:
			return bytes.Contains(data[pos+2:], []byte{0xff, endOfImage})
		case marker == endOfImage:
			return false
		case marker == 0x00 || marker == 0x01 || marker >= 0xd0 && marker <= 0xd7:
			pos += 2
		default:
			pos += 2 + int(binary.BigEndian.Uint16(data[pos+2:]))
		}
	}
	return false
}

// isGIFComplete reports whether the first frame is stored in full. Later data
// is ignored because the file is displayable without it.
func isGIFComplete(data []byte) bool {
	const extension, frame = 0x21, 0x2c
	colorTable := func(flags byte) int {
		if flags&0x80 == 0 {
			return 0
		}
		return 3 << (flags&7 + 1)
	}
	pos := 13 + colorTable(data[10])
	for pos+10 < len(data) {
		isFrame := data[pos] == frame
		switch {
		case isFrame:
			pos += 11 + colorTable(data[pos+9])
		case data[pos] == extension:
			pos += 2
		default:
			return false
		}
		for pos < len(data) && data[pos] != 0 {
			pos += 1 + int(data[pos])
		}
		if pos >= len(data) {
			return false
		}
		pos++
		if isFrame {
			return true
		}
	}
	return false
}

func isWebP(data []byte) bool {
	if len(data) < 30 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return false
	}
	if uint64(binary.LittleEndian.Uint32(data[4:8]))+8 > uint64(len(data)) {
		return false
	}
	switch string(data[12:16]) {
	case "VP8 ":
		width := binary.LittleEndian.Uint16(data[26:28]) & 0x3fff
		height := binary.LittleEndian.Uint16(data[28:30]) & 0x3fff
		return data[20]&1 == 0 && bytes.Equal(data[23:26], []byte{0x9d, 0x01, 0x2a}) && width > 0 && height > 0
	case "VP8L":
		return data[20] == 0x2f && data[24]>>5 == 0
	case "VP8X":
		return binary.LittleEndian.Uint32(data[16:20]) == 10
	default:
		return false
	}
}
