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
// when the bytes do not carry a valid header with nonzero dimensions. It does
// not decode the pixels.
func DetectType(data []byte) string {
	if isWebP(data) {
		return "image/webp"
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return ""
	}
	return "image/" + format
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
