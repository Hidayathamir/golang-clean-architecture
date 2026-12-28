package imagekit_test

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"slices"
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

	thumbnail := append([]byte("Exif\x00\x00"), jpegFile.Bytes()...)
	withThumbnail := append([]byte{0xff, 0xd8, 0xff, 0xe1, byte((len(thumbnail) + 2) >> 8), byte(len(thumbnail) + 2)}, thumbnail...)
	withThumbnail = append(withThumbnail, jpegFile.Bytes()[2:]...)
	var animated bytes.Buffer
	require.NoError(t, gif.EncodeAll(&animated, &gif.GIF{Image: []*image.Paletted{picture, picture}, Delay: []int{1, 1}}))

	for name, test := range map[string]struct {
		data []byte
		want string
	}{
		"jpeg":                     {jpegFile.Bytes(), "image/jpeg"},
		"png":                      {pngFile.Bytes(), "image/png"},
		"gif":                      {gifFile.Bytes(), "image/gif"},
		"webp lossy":               {lossy, "image/webp"},
		"webp lossless":            {lossless, "image/webp"},
		"jpeg thumbnail":           {withThumbnail, "image/jpeg"},
		"jpeg cut after thumbnail": {withThumbnail[:len(withThumbnail)-2], ""},
		"jpeg motion photo":        {append(bytes.Clone(jpegFile.Bytes()), "video\xff\xda\x00\x01more"...), "image/jpeg"},
		"gif newline":              {append(bytes.Clone(gifFile.Bytes()), '\n'), "image/gif"},
		"gif animated":             {animated.Bytes(), "image/gif"},
		"jpeg truncated":           {jpegFile.Bytes()[:jpegFile.Len()-2], ""},
		"png truncated":            {pngFile.Bytes()[:pngFile.Len()-12], ""},
		"png header":               {pngFile.Bytes()[:33], ""},
		"gif truncated":            {gifFile.Bytes()[:gifFile.Len()-2], ""},
		"webp truncated":           {lossy[:len(lossy)-4], ""},
		"jpeg magic":               {[]byte("\xff\xd8\xff\xe0not-an-image"), ""},
		"text":                     {[]byte("dummy image content"), ""},
		"empty":                    {nil, ""},
	} {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, test.want, imagekit.DetectType(test.data))
		})
	}
}

// TestDetectTypeAcceptsAppendedData covers phone motion photos, which append a
// video to a normal JPEG.
func TestDetectTypeAcceptsAppendedData(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	picture := image.NewGray(image.Rect(0, 0, 64, 64))
	for i := range picture.Pix {
		picture.Pix[i] = byte(random.Uint32())
	}
	var file bytes.Buffer
	require.NoError(t, jpeg.Encode(&file, picture, nil))
	for range 200 {
		video := make([]byte, 200_000)
		for i := range video {
			video[i] = byte(random.Uint32())
		}
		require.Equal(t, "image/jpeg", imagekit.DetectType(append(bytes.Clone(file.Bytes()), video...)))
	}
	for size := range file.Len() - 1 {
		require.Empty(t, imagekit.DetectType(file.Bytes()[:size]), "cut at %d", size)
	}
}

func TestDetectTypeAcceptsPaddedSegments(t *testing.T) {
	var file bytes.Buffer
	require.NoError(t, jpeg.Encode(&file, image.NewGray(image.Rect(0, 0, 8, 8)), nil))
	data := file.Bytes()
	second := 2 + 2 + int(data[4])<<8 + int(data[5])
	for _, padding := range [][]byte{{0}, {0, 0}, {0xff, 0}, {0xff, 0xff}} {
		padded := slices.Concat(data[:second], padding, data[second:])
		_, err := jpeg.Decode(bytes.NewReader(padded))
		require.NoError(t, err)
		require.Equal(t, "image/jpeg", imagekit.DetectType(padded), "padding %x", padding)
	}
}
