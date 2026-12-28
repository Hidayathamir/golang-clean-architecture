package testkit

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/mock"
)

// MediaSigner returns a MediaUsecase fake that marks every URL as signed.
func MediaSigner() *mock.MediaUsecaseMock {
	return &mock.MediaUsecaseMock{SignReadURLsFunc: func(_ context.Context, urls []*string) error {
		for _, url := range urls {
			*url += "?signed"
		}
		return nil
	}}
}
