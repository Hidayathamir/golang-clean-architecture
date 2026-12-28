package mediausecase

import (
	"context"
	"errors"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/s3key"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
)

const readURLExpiry = time.Hour

// SignReadURLs replaces each stored media URL in place with a time-limited
// read URL. Callers must pass only media the viewer is allowed to see. URLs
// that do not point at the media bucket stay unchanged.
func (u *MediaUsecaseImpl) SignReadURLs(ctx context.Context, urls []*string) error {
	keys := []string{}
	targets := []*string{}
	for _, url := range urls {
		key := s3key.KeyFromImageURL(u.Cfg.GetAWSEndpoints(), *url)
		if key == *url {
			continue
		}
		keys = append(keys, key)
		targets = append(targets, url)
	}
	if len(keys) == 0 {
		return nil
	}

	res, err := u.MediaStorage.PresignRead(ctx, dto.S3PresignReadRequest{Keys: keys, ExpiresIn: readURLExpiry})
	if err != nil {
		return errkit.AddFuncName(err, "mediausecase.(*MediaUsecaseImpl).SignReadURLs")
	}
	if len(res.URLs) != len(targets) {
		err := errors.New("signed URL count does not match the request")
		return errkit.AddFuncName(err, "mediausecase.(*MediaUsecaseImpl).SignReadURLs")
	}
	for i, target := range targets {
		*target = res.URLs[i]
	}
	return nil
}
