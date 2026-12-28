package s3key

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/bucketname"
)

const maxFilenameLength = 128

func Image(userID int64, filename string) string {
	return fmt.Sprintf("users/%d/%d-%s_%s", userID, time.Now().Unix(), randomSuffix(), safeFilename(filename))
}

func randomSuffix() string {
	var buf [6]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return hex.EncodeToString(buf[:])
}

func safeFilename(filename string) string {
	filename = strings.ReplaceAll(filename, "\\", "/")
	if i := strings.LastIndex(filename, "/"); i >= 0 {
		filename = filename[i+1:]
	}

	var b strings.Builder
	for _, r := range filename {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}

	name := strings.Trim(b.String(), ".")
	if len(name) > maxFilenameLength {
		name = name[len(name)-maxFilenameLength:]
	}
	if name == "" {
		name = "file"
	}

	return name
}

func ImageURL(baseEndpoint string, key string) string {
	return fmt.Sprintf("%s/%s/%s", baseEndpoint, bucketname.Image, key)
}

// RewritePresignURL swaps the endpoint a presigned URL was signed for with
// the browser-facing one. The signature covers path and query, not scheme
// or host, so MinIO still accepts the rewritten URL.
func RewritePresignURL(url string, fromEndpoint string, toEndpoint string) string {
	fromEndpoint = strings.TrimSuffix(fromEndpoint, "/")
	toEndpoint = strings.TrimSuffix(toEndpoint, "/")
	return strings.Replace(url, fromEndpoint, toEndpoint, 1)
}

// KeyFromImageURL is the inverse of ImageURL: it strips whichever endpoint
// the URL was built with and the bucket prefix so a stored URL can be
// turned back into an S3 object key. Stored URLs may carry the internal
// or the browser-facing endpoint, depending on when they were written.
func KeyFromImageURL(endpoints []string, url string) string {
	for _, baseEndpoint := range endpoints {
		prefix := fmt.Sprintf("%s/%s/", strings.TrimSuffix(baseEndpoint, "/"), bucketname.Image)
		if key := strings.TrimPrefix(url, prefix); key != url {
			return key
		}
	}
	// The reason a bare-key fallback exists is because pre-migration rows carry old localhost endpoints, and returning the full URL would make DeleteObject target a nonexistent key.
	if stripped := stripBucketAfterAuthority(url); stripped != "" {
		return stripped
	}
	return url
}

// MediaKey returns the object key of a URL on one of our own endpoints. Any
// query, such as an old signature, is ignored. Other URLs return false.
func MediaKey(endpoints []string, raw string) (string, bool) {
	raw, _, _ = strings.Cut(raw, "?")
	for _, endpoint := range endpoints {
		prefix := ImageURL(strings.TrimSuffix(endpoint, "/"), "")
		if key, found := strings.CutPrefix(raw, prefix); found && key != "" {
			return key, true
		}
	}
	return "", false
}

// stripBucketAfterAuthority returns the object key after the bucket segment
// following the URL authority, or "" when the shape does not match. The
// browser form (/image/image/<key>) is tried first because it is the only
// shape whose first segment alone would corrupt the key; a key that
// literally starts with "image/" stays ambiguous by design.
func stripBucketAfterAuthority(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return ""
	}
	for _, prefix := range []string{
		"/" + bucketname.Image + "/" + bucketname.Image + "/",
		"/" + bucketname.Image + "/",
	} {
		if !strings.HasPrefix(parsed.Path, prefix) {
			continue
		}
		key := strings.TrimPrefix(parsed.Path, prefix)
		if key == "" {
			return ""
		}
		return key
	}
	return ""
}

// OwnerID returns the user that owns an upload key, or 0 for any other key.
func OwnerID(key string) int64 {
	segments := strings.Split(key, "/")
	if len(segments) != 3 {
		return 0
	}
	userID, err := strconv.ParseInt(segments[1], 10, 64)
	if err != nil || !OwnedBy(key, userID) {
		return 0
	}
	return userID
}

func OwnedBy(key string, userID int64) bool {
	segments := strings.Split(key, "/")
	if userID <= 0 || len(segments) != 3 || segments[0] != "users" || segments[1] != strconv.FormatInt(userID, 10) {
		return false
	}
	name := segments[2]
	if name == "" || name == "." || name == ".." {
		return false
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-') {
			return false
		}
	}
	return true
}
