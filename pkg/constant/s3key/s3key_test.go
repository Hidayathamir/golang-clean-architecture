package s3key_test

import (
	"strings"
	"testing"

	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/s3key"
)

func TestAccountKeyOwnership(t *testing.T) {
	for _, filename := range []string{"photo.jpg", "a/b", "山田.jpg", strings.Repeat("z", 200)} {
		key := s3key.Image(123, filename)
		if !s3key.OwnedBy(key, 123) || s3key.OwnedBy(key, 12) {
			t.Fatal(key)
		}
	}
	for _, key := range []string{"alice/file", "users/123/..", "users/123/%2F", "users/123/../2/file", "users/0123/file"} {
		if s3key.OwnedBy(key, 123) {
			t.Fatal(key)
		}
	}
}

func TestImageBuildsDistinctKeysForRepeatedUploads(t *testing.T) {
	first := s3key.Image(42, "photo.jpg")
	second := s3key.Image(42, "photo.jpg")

	if first == second {
		t.Fatalf("two presigns produced the same key: %q", first)
	}
	if !s3key.OwnedBy(first, 42) || !s3key.OwnedBy(second, 42) || s3key.OwnedBy(first, 4) {
		t.Fatalf("key is not namespaced by user: %q, %q", first, second)
	}
}

func TestImageKeepsClientFilenameInsideTheUserPrefix(t *testing.T) {
	cases := map[string]string{
		"../../etc/passwd": "passwd",
		"dir/photo.png":    "photo.png",
		"photo one.jpg":    "photo_one.jpg",
		"photo?x=1#frag":   "photo_x_1_frag",
	}

	for filename, wantSuffix := range cases {
		key := s3key.Image(42, filename)
		if !strings.HasPrefix(key, "users/42/") || !s3key.OwnedBy(key, 42) {
			t.Errorf("%q escaped the user prefix: %q", filename, key)
		}
		if !strings.HasSuffix(key, wantSuffix) {
			t.Errorf("%q: want suffix %q, got %q", filename, wantSuffix, key)
		}
		if strings.Contains(key, "..") || strings.Contains(key, "?") {
			t.Errorf("%q produced a dangerous key: %q", filename, key)
		}
	}
}

func TestRewritePresignURLSwapsEndpoint(t *testing.T) {
	url := "http://minio:9000/image/bob/photo.jpg?X-Amz-Signature=abc"
	got := s3key.RewritePresignURL(url, "http://minio:9000", "http://localhost:23001/image")
	want := "http://localhost:23001/image/image/bob/photo.jpg?X-Amz-Signature=abc"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestKeyFromImageURLAcceptsBrowserEndpoint(t *testing.T) {
	key := "bob/photo.jpg"
	browserURL := s3key.ImageURL("http://localhost:23001/image", key)
	got := s3key.KeyFromImageURL([]string{"http://localhost:23001/image", "http://minio:9000"}, browserURL)
	if got != key {
		t.Fatalf("got %q, want %q", got, key)
	}
}

func TestKeyFromImageURLAcceptsInternalEndpoint(t *testing.T) {
	key := "bob/photo.jpg"
	internalURL := s3key.ImageURL("http://minio:9000", key)
	got := s3key.KeyFromImageURL([]string{"http://localhost:23001/image", "http://minio:9000"}, internalURL)
	if got != key {
		t.Fatalf("got %q, want %q", got, key)
	}
}

func TestKeyFromImageURLFallbackBrowserShape(t *testing.T) {
	got := s3key.KeyFromImageURL([]string{"http://minio:9000"}, "http://localhost:9999/image/image/bob/x.jpg")
	if got != "bob/x.jpg" {
		t.Fatalf("got %q, want bob/x.jpg", got)
	}
}

func TestKeyFromImageURLFallbackKeepsNestedKey(t *testing.T) {
	got := s3key.KeyFromImageURL([]string{"http://other:9000"}, "http://localhost:9100/image/bob/image/x.jpg")
	if got != "bob/image/x.jpg" {
		t.Fatalf("got %q, want bob/image/x.jpg", got)
	}
}
