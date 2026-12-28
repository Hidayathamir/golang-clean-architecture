package imageusecase_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"mime/multipart"
	"slices"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/internal/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var errDeleteS3 = errors.New("s3 delete failed")

func newFakeDB(t *testing.T) (gormDB *gorm.DB, sqlMockDB sqlmock.Sqlmock) {
	t.Helper()

	var sqlDB *sql.DB
	var err error

	sqlDB, sqlMockDB, err = sqlmock.New()
	require.NoError(t, err)

	gormDB, err = gorm.Open(postgres.New(postgres.Config{Conn: sqlDB, PreferSimpleProtocol: true}), &gorm.Config{})
	require.NoError(t, err)

	return gormDB, sqlMockDB
}

func newFileHeader(t *testing.T, filename string, content []byte) *multipart.FileHeader {
	t.Helper()

	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("file", filename)
	require.NoError(t, err)
	_, err = part.Write(content)
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	reader := multipart.NewReader(&buf, writer.Boundary())
	form, err := reader.ReadForm(int64(buf.Len()))
	require.NoError(t, err)

	t.Cleanup(func() {
		require.NoError(t, form.RemoveAll())
	})

	return form.File["file"][0]
}

// searchableImages returns a repository where every image is live except the
// given deleted ones. Rows come back in reverse order.
func searchableImages(deleted ...int64) *mock.ImageRepositoryMock {
	return &mock.ImageRepositoryMock{FindByIDsFunc: func(_ context.Context, _ *gorm.DB, imageList *entity.ImageList, ids []int64) error {
		for _, id := range slices.Backward(ids) {
			if !slices.Contains(deleted, id) {
				*imageList = append(*imageList, entity.Image{ID: id, Caption: "current"})
			}
		}
		return nil
	}}
}
