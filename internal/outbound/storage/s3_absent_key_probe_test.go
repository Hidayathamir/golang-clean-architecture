package storage_test

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/storage"
	"github.com/Hidayathamir/golang-clean-architecture/internal/provider"
	"github.com/stretchr/testify/require"
)

// TestS3DeleteAbsentKey verifies the S3 allowlist assumption: DeleteObject on
// a missing key succeeds (idempotent), so redelivery re-delete is a no-op.
// Requires PROBE_S3=1 and the local disposable project.
func TestS3DeleteAbsentKey(t *testing.T) {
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
	client := storage.NewImageStorage(cfg, provider.NewAWSS3Client(cfg))
	for i := 0; i < 2; i++ {
		_, err := client.DeleteObject(context.Background(), dto.S3DeleteObjectRequest{
			Bucket: "image",
			Key:    "probe/" + cfg.GetDatabaseName() + "/absent.jpg",
		})
		require.NoError(t, err, "absent-key delete #%d must succeed", i+1)
	}
}
