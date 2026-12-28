package storage_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/storage"
	"github.com/Hidayathamir/golang-clean-architecture/internal/provider"
	"github.com/Hidayathamir/golang-clean-architecture/internal/testkit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/s3key"
	"github.com/stretchr/testify/require"
)

// TestS3DeleteAbsentKey verifies the S3 allowlist assumption: DeleteObject on
// a missing key succeeds (idempotent), so redelivery re-delete is a no-op.
// Requires PROBE_S3=1 and the local disposable project.
func TestS3DeleteAbsentKey(t *testing.T) {
	cfg, client := probeStorage(t)
	for i := 0; i < 2; i++ {
		_, err := client.DeleteObject(context.Background(), dto.S3DeleteObjectRequest{
			Bucket: "image",
			Key:    "probe/" + cfg.GetDatabaseName() + "/absent.jpg",
		})
		require.NoError(t, err, "absent-key delete #%d must succeed", i+1)
	}
}

func probeStorage(t *testing.T) (*config.Config, storage.ImageStorage) {
	t.Helper()
	if os.Getenv("PROBE_S3") != "1" {
		t.Skip("requires the disposable MinIO probe")
	}
	cfg := config.DisposableTestConfig(false)
	if cfg == nil {
		t.Skip("requires a disposable test project")
	}
	port, err := exec.Command("docker", "--context", "default", "compose", "-p", cfg.GetDatabaseName(),
		"-f", "../../../docker-compose.yml", "-f", "../../../docker-compose.e2e.yml", "port", "minio", "9000").Output()
	require.NoError(t, err)
	require.Equal(t, "127.0.0.1:39100", strings.TrimSpace(string(port)))
	cfg.Set(config.AWSBaseEndpoint, "http://127.0.0.1:39100")
	cfg.Set(config.AWSExternalEndpoint, "")
	return cfg, storage.NewImageStorage(cfg, provider.NewAWSS3Client(cfg))
}

// TestS3UploadValidation verifies against real MinIO that only bytes of the
// declared image type validate, and that a signed URL cannot replace them.
func TestS3UploadValidation(t *testing.T) {
	cfg, client := probeStorage(t)
	picture := testkit.SampleJPEG()
	cfg.SetImageMaxUploadBytes(int64(len(picture)))
	ctx := context.Background()

	put := func(url, contentType, condition string, body []byte) (int, string) {
		req, err := http.NewRequest(http.MethodPut, url, bytes.NewReader(body))
		require.NoError(t, err)
		req.Header.Set("Content-Type", contentType)
		if condition != "" {
			req.Header.Set("If-None-Match", condition)
		}
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer func() { require.NoError(t, res.Body.Close()) }()
		reply, err := io.ReadAll(res.Body)
		require.NoError(t, err)
		return res.StatusCode, string(reply)
	}

	for name, test := range map[string]struct {
		contentType string
		body        []byte
		valid       bool
	}{
		"valid":      {"image/jpeg", picture, true},
		"text":       {"image/jpeg", []byte("dummy image content"), false},
		"empty":      {"image/jpeg", nil, false},
		"wrong type": {"image/png", picture, false},
		"over cap":   {"image/jpeg", append(append([]byte{}, picture...), 0), false},
	} {
		t.Run(name, func(t *testing.T) {
			key := s3key.Image(7, "probe.jpg")
			before, err := client.ObjectExists(ctx, dto.S3ObjectExistsRequest{Key: key})
			require.NoError(t, err)
			require.False(t, before.Exists)

			signed, err := client.PresignUploadImage(ctx, dto.S3PresignUploadRequest{Key: key, ContentType: test.contentType, ExpiresIn: time.Minute})
			require.NoError(t, err)
			t.Cleanup(func() {
				_, err := client.DeleteObject(ctx, dto.S3DeleteObjectRequest{Bucket: "image", Key: key})
				require.NoError(t, err)
			})
			status, reply := put(signed.UploadURL, test.contentType, "", test.body)
			require.Equal(t, http.StatusBadRequest, status)
			require.Contains(t, reply, "headers present in the request which were not signed")
			status, _ = put(signed.UploadURL, test.contentType, "*", test.body)
			require.Equal(t, http.StatusOK, status)
			status, _ = put(signed.UploadURL, test.contentType, "*", []byte("replacement"))
			require.Equal(t, http.StatusPreconditionFailed, status)

			got, err := client.ObjectExists(ctx, dto.S3ObjectExistsRequest{Key: key})
			require.NoError(t, err)
			require.True(t, got.Exists)
			require.Equal(t, int64(len(test.body)), got.Size)
			require.Equal(t, test.valid, got.ValidImage)
		})
	}
}
