package storage_test

import (
	"context"
	"os"
	"testing"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/storage"
	"github.com/Hidayathamir/golang-clean-architecture/internal/provider"
	"github.com/stretchr/testify/require"
)

// TestS3DeleteAbsentKey verifies the S3 allowlist assumption: DeleteObject on
// a missing key succeeds (idempotent), so redelivery re-delete is a no-op.
// Runs only when MinIO is reachable (PROBE_S3=1); real impl, no mock.
func TestS3DeleteAbsentKey(t *testing.T) {
	if os.Getenv("PROBE_S3") == "" {
		t.Skip("PROBE_S3 unset: needs live MinIO")
	}
	cfg := config.NewConfig()
	client := storage.NewImageStorage(cfg, provider.NewAWSS3Client(cfg))
	for i := 0; i < 2; i++ {
		_, err := client.DeleteObject(context.Background(), dto.S3DeleteObjectRequest{
			Bucket: "image",
			Key:    "probe/absent-key-never-existed.jpg",
		})
		require.NoError(t, err, "absent-key delete #%d must succeed", i+1)
	}
}
