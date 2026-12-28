package integration_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dependency_injection"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/inbound/http/route"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/storage"
	"github.com/Hidayathamir/golang-clean-architecture/internal/provider"
	"github.com/Hidayathamir/golang-clean-architecture/internal/testkit"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/mediausecase"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/s3key"
	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/require"
)

// TestS3PrivateRead verifies through the real proxy that only an unexpired
// signature for the exact object reads from the private bucket.
func TestS3PrivateRead(t *testing.T) {
	cfg := testkit.DisposableStorage(t, "../..")
	cfg.SetAWSExternalEndpoint("http://127.0.0.1:33001")
	ctx := context.Background()
	s3Client := provider.NewAWSS3Client(cfg)
	client := storage.NewImageStorage(cfg, s3Client)
	media := storage.NewMediaStorage(cfg, s3Client)
	signer := mediausecase.NewMediaUsecase(cfg, media)

	next := func(ctx *fiber.Ctx) error { return ctx.Next() }
	app := fiber.New()
	route.Setup(app, &dependency_injection.Controllers{}, &dependency_injection.Middlewares{
		AuthMiddleware: next, CORSMiddleware: next, TraceIDMiddleware: next, OtelFiberMiddleware: next,
		RecoverMiddleware: next, RateLimitGuestMiddleware: next, LoginRateLimitMiddleware: next,
	}, cfg.GetAWSProxyEndpoint(), cfg.GetEffectiveImageMaxUploadBytes())
	send := func(method, url string, body []byte) (int, string, []byte) {
		req := httptest.NewRequest(method, strings.TrimPrefix(url, "http://127.0.0.1:33001"), bytes.NewReader(body))
		if method == http.MethodPut {
			req.Header.Set("Content-Type", "image/jpeg")
		}
		res, err := app.Test(req, 10_000)
		require.NoError(t, err)
		defer func() { require.NoError(t, res.Body.Close()) }()
		data, err := io.ReadAll(res.Body)
		require.NoError(t, err)
		return res.StatusCode, res.Header.Get("Content-Type"), data
	}

	picture := testkit.SampleJPEG()
	keys := []string{s3key.Image(7, "first.jpg"), s3key.Image(8, "second.jpg")}
	for _, key := range keys {
		signed, err := client.PresignUploadImage(ctx, dto.S3PresignUploadRequest{Key: key, ContentType: "image/jpeg", ExpiresIn: time.Minute})
		require.NoError(t, err)
		status, _, _ := send(http.MethodPut, signed.UploadURL, picture)
		require.Equal(t, http.StatusOK, status)
		t.Cleanup(func() {
			_, err := client.DeleteObject(ctx, dto.S3DeleteObjectRequest{Bucket: "image", Key: key})
			require.NoError(t, err)
		})
	}

	stored := s3key.ImageURL(cfg.GetAWSBrowserEndpoint(), keys[0])
	status, _, _ := send(http.MethodGet, stored, nil)
	require.Equal(t, http.StatusForbidden, status, "unsigned read")

	readURL := stored
	require.NoError(t, signer.SignReadURLs(ctx, []*string{&readURL}))
	status, contentType, data := send(http.MethodGet, readURL, nil)
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, "image/jpeg", contentType)
	require.Equal(t, picture, data)

	avatar, err := signer.StoredAvatarURL(ctx, 7, readURL)
	require.NoError(t, err)
	require.Equal(t, stored, avatar, "a stored avatar must not keep its signature")
	require.NoError(t, signer.SignAvatarURLs(ctx, dto.AvatarURLList{{UserID: 7, URL: &avatar}}))
	status, _, data = send(http.MethodGet, avatar, nil)
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, picture, data)
	foreign := s3key.ImageURL(cfg.GetAWSBrowserEndpoint(), keys[1])
	require.NoError(t, signer.SignAvatarURLs(ctx, dto.AvatarURLList{{UserID: 7, URL: &foreign}}))
	status, _, _ = send(http.MethodGet, foreign, nil)
	require.Equal(t, http.StatusForbidden, status, "an avatar must not open another user's image")

	status, _, _ = send(http.MethodGet, strings.Replace(readURL, keys[0], keys[1], 1), nil)
	require.Equal(t, http.StatusForbidden, status, "signature reused for another object")

	short, err := media.PresignRead(ctx, dto.S3PresignReadRequest{Keys: keys[:1], ExpiresIn: time.Second})
	require.NoError(t, err)
	time.Sleep(2500 * time.Millisecond)
	status, _, _ = send(http.MethodGet, short.URLs[0], nil)
	require.Equal(t, http.StatusForbidden, status, "expired read")
}
