package repository_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/repository"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func disposableSchema(t *testing.T) (*config.Config, *gorm.DB) {
	t.Helper()
	cfg := config.DisposableTestConfig(true)
	if cfg == nil {
		t.Skip("requires the disposable PostgreSQL runner")
	}
	schema := fmt.Sprintf("probe_%d", time.Now().UnixNano())
	dsn := fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=disable search_path=%s",
		cfg.GetDatabaseHost(), cfg.GetDatabasePort(), cfg.GetDatabaseUsername(), cfg.GetDatabasePassword(), cfg.GetDatabaseName(), schema)
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, pool.Close()) })
	var name string
	require.NoError(t, db.Raw("SELECT current_database()").Row().Scan(&name))
	require.Equal(t, cfg.GetDatabaseName(), name)
	require.NoError(t, db.Exec("CREATE SCHEMA "+schema).Error)
	t.Cleanup(func() { require.NoError(t, db.Exec("DROP SCHEMA "+schema+" CASCADE").Error) })
	return cfg, db
}

func TestConcurrentRecountsPostgres(t *testing.T) {
	cfg, db := disposableSchema(t)
	for _, query := range []string{
		"CREATE TABLE images (id bigint PRIMARY KEY, like_count int, comment_count int)",
		"CREATE TABLE users (id bigint PRIMARY KEY)",
		"CREATE TABLE likes (image_id bigint, deleted_at timestamptz)",
		"CREATE TABLE comments (image_id bigint, deleted_at timestamptz)",
		"CREATE TABLE follows (follower_id bigint, following_id bigint, deleted_at timestamptz)",
		"CREATE TABLE user_stats (user_id bigint UNIQUE, follower_count int, following_count int, updated_at timestamptz)",
		"INSERT INTO users VALUES (1)",
		"INSERT INTO images VALUES (1,8,8)",
		"INSERT INTO likes SELECT 1,NULL FROM generate_series(1,10)",
		"INSERT INTO likes VALUES (1,now())",
		"INSERT INTO comments SELECT * FROM likes",
		"INSERT INTO follows SELECT n,1,NULL FROM generate_series(2,11) n",
	} {
		require.NoError(t, db.Exec(query).Error)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	images := repository.NewImageRepository(cfg)
	stats := repository.NewUserStatRepository(cfg)
	for _, recount := range []func(context.Context, *gorm.DB, int64, int) error{
		images.IncrementLikeCountByID, images.IncrementCommentCountByID, stats.IncrementFollowerCountByID,
	} {
		start := make(chan struct{})
		results := make(chan error, 2)
		for range 2 {
			go func() {
				<-start
				results <- recount(ctx, db, 1, 2)
			}()
		}
		close(start)
		for range 2 {
			require.NoError(t, <-results)
		}
	}
	var likes, comments, followers, following int
	require.NoError(t, db.Raw("SELECT like_count, comment_count FROM images WHERE id=1").Row().Scan(&likes, &comments))
	require.NoError(t, db.Raw("SELECT follower_count, following_count FROM user_stats WHERE user_id=1").Row().Scan(&followers, &following))
	require.Equal(t, []int{10, 10, 10, 0}, []int{likes, comments, followers, following})
}
