package testkit

import (
	"bytes"
	"image"
	"image/jpeg"
)

// SampleJPEG returns the bytes of a small valid JPEG file.
func SampleJPEG() []byte {
	var file bytes.Buffer
	err := jpeg.Encode(&file, image.NewGray(image.Rect(0, 0, 8, 8)), nil)
	if err != nil {
		panic(err)
	}
	return file.Bytes()
}
