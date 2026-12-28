package mediausecase_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/mock"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/mediausecase"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
	"github.com/stretchr/testify/require"
)

const origin = "https://app.example/image/image/"

func newMediaUsecase() *mediausecase.MediaUsecaseImpl {
	cfg := config.NewConfig()
	cfg.SetAWSExternalEndpoint("https://app.example")
	return mediausecase.NewMediaUsecase(cfg, &mock.MediaStorageMock{PresignReadFunc: func(_ context.Context, req dto.S3PresignReadRequest) (dto.S3PresignReadResponse, error) {
		res := dto.S3PresignReadResponse{}
		for _, key := range req.Keys {
			res.URLs = append(res.URLs, origin+key+"?fresh")
		}
		return res, nil
	}})
}

func TestAvatarURLs(t *testing.T) {
	u := newMediaUsecase()
	for name, test := range map[string]struct{ stored, want string }{
		"own upload":           {origin + "users/7/a.png", origin + "users/7/a.png?fresh"},
		"stored old signature": {origin + "users/7/a.png?expired", origin + "users/7/a.png?fresh"},
		"another user's image": {origin + "users/8/private.png", origin + "users/8/private.png"},
		"external":             {"https://cdn.example/image/users/7/a.png?size=2", "https://cdn.example/image/users/7/a.png?size=2"},
		"empty":                {"", ""},
	} {
		t.Run(name, func(t *testing.T) {
			url := test.stored
			require.NoError(t, u.SignAvatarURLs(context.Background(), dto.AvatarURLList{{UserID: 7, URL: &url}}))
			require.Equal(t, test.want, url)
		})
	}
}

func TestStoredAvatarURL(t *testing.T) {
	u := newMediaUsecase()
	for given, want := range map[string]string{
		origin + "users/7/a.png?X-Amz-Signature=x": origin + "users/7/a.png",
		"https://cdn.example/a.png?size=2":         "https://cdn.example/a.png?size=2",
	} {
		stored, err := u.StoredAvatarURL(context.Background(), 7, given)
		require.NoError(t, err)
		require.Equal(t, want, stored)
	}
	_, err := u.StoredAvatarURL(context.Background(), 7, origin+"users/8/private.png?X-Amz-Signature=x")
	require.Error(t, err)
	require.Equal(t, http.StatusBadRequest, errkit.GetHTTPError(err).HTTPCode)
}
