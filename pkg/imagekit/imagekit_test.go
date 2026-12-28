package imagekit_test

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/Hidayathamir/golang-clean-architecture/pkg/imagekit"
	"github.com/stretchr/testify/require"
)

func TestDetectType(t *testing.T) {
	picture := image.NewPaletted(image.Rect(0, 0, 2, 2), color.Palette{color.Black, color.White})
	var jpegFile, pngFile, gifFile bytes.Buffer
	require.NoError(t, jpeg.Encode(&jpegFile, picture, nil))
	require.NoError(t, png.Encode(&pngFile, picture))
	require.NoError(t, gif.Encode(&gifFile, picture, nil))
	lossy, err := base64.StdEncoding.DecodeString("UklGRiIAAABXRUJQVlA4IBYAAAAwAQCdASoBAAEADsD+JaQAA3AAAAAA")
	require.NoError(t, err)
	lossless, err := base64.StdEncoding.DecodeString("UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA==")
	require.NoError(t, err)

	for name, test := range map[string]struct {
		data []byte
		want string
	}{
		"jpeg":           {jpegFile.Bytes(), "image/jpeg"},
		"png":            {pngFile.Bytes(), "image/png"},
		"gif":            {gifFile.Bytes(), "image/gif"},
		"webp lossy":     {lossy, "image/webp"},
		"webp lossless":  {lossless, "image/webp"},
		"jpeg truncated": {jpegFile.Bytes()[:jpegFile.Len()-2], ""},
		"png truncated":  {pngFile.Bytes()[:pngFile.Len()-12], ""},
		"png header":     {pngFile.Bytes()[:33], ""},
		"gif truncated":  {gifFile.Bytes()[:gifFile.Len()-1], ""},
		"webp truncated": {lossy[:len(lossy)-4], ""},
		"jpeg magic":     {[]byte("\xff\xd8\xff\xe0not-an-image"), ""},
		"text":           {[]byte("dummy image content"), ""},
		"empty":          {nil, ""},
	} {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, test.want, imagekit.DetectType(test.data))
		})
	}
}
