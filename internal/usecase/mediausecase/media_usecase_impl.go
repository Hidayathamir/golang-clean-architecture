package mediausecase

import (
	"context"
	"errors"
	"net/http"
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

// SignAvatarURLs signs the avatars that users uploaded themselves. An avatar
// that points at another user's object stays unsigned, so nobody can use an
// avatar to read an image they may not see. External URLs stay unchanged.
func (u *MediaUsecaseImpl) SignAvatarURLs(ctx context.Context, avatars dto.AvatarURLList) error {
	urls := []*string{}
	for _, avatar := range avatars {
		key, ours := s3key.MediaKey(u.Cfg.GetAWSEndpoints(), *avatar.URL)
		if !ours || !s3key.OwnedBy(key, avatar.UserID) {
			continue
		}
		*avatar.URL = s3key.ImageURL(u.Cfg.GetAWSBrowserEndpoint(), key)
		urls = append(urls, avatar.URL)
	}
	err := u.SignReadURLs(ctx, urls)
	if err != nil {
		return errkit.AddFuncName(err, "mediausecase.(*MediaUsecaseImpl).SignAvatarURLs")
	}
	return nil
}

// StoredAvatarURL returns the form of an avatar URL to store. It removes the
// signature from the user's own media URL and rejects media of other users.
func (u *MediaUsecaseImpl) StoredAvatarURL(_ context.Context, userID int64, url string) (string, error) {
	key, ours := s3key.MediaKey(u.Cfg.GetAWSEndpoints(), url)
	if !ours {
		return url, nil
	}
	if !s3key.OwnedBy(key, userID) {
		err := errors.New("avatar_url must be your own upload")
		err = errkit.SetMessage(errkit.SetCode(err, http.StatusBadRequest), "avatar_url must be your own upload")
		return "", errkit.AddFuncName(err, "mediausecase.(*MediaUsecaseImpl).StoredAvatarURL")
	}
	return s3key.ImageURL(u.Cfg.GetAWSBrowserEndpoint(), key), nil
}
