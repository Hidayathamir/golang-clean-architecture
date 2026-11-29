package userusecase_test

import (
	"database/sql"
	"testing"

	"context"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/mock"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/cache"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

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

func newUserCacheMock(t *testing.T) cache.UserCache {
	t.Helper()

	return &mock.UserCacheMock{
		GetFunc: func(ctx context.Context, id int64) (*dto.UserAuth, error) {
			return nil, nil
		},
		SetFunc: func(ctx context.Context, userAuth *dto.UserAuth) error {
			return nil
		},
		DeleteFunc: func(ctx context.Context, id int64) error {
			return nil
		},
	}
}
