package testkit

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/mock"
)

// MediaSigner returns a MediaUsecase fake that marks every URL as signed.
func MediaSigner() *mock.MediaUsecaseMock {
	return &mock.MediaUsecaseMock{SignReadURLsFunc: func(_ context.Context, urls []*string) error {
		for _, url := range urls {
			*url += "?signed"
		}
		return nil
	}, SignAvatarURLsFunc: func(_ context.Context, avatars dto.AvatarURLList) error {
		for _, avatar := range avatars {
			if *avatar.URL != "" {
				*avatar.URL += "?signed"
			}
		}
		return nil
	}, StoredAvatarURLFunc: func(_ context.Context, _ int64, url string) (string, error) {
		return url, nil
	}}
}
