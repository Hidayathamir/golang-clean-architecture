package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/internal/mock"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/search"
	"github.com/Hidayathamir/golang-clean-architecture/internal/testkit"
	"github.com/Hidayathamir/golang-clean-architecture/internal/usecase/imageusecase"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/indexname"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/topic"
	"github.com/elastic/go-elasticsearch/v8"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type interruptedSearch struct {
	search.ImageSearch
	beforeIndex func()
}

func (s *interruptedSearch) IndexImage(ctx context.Context, document *dto.ImageDocument, version int64) error {
	if interrupt := s.beforeIndex; interrupt != nil {
		s.beforeIndex = nil
		interrupt()
	}
	return s.ImageSearch.IndexImage(ctx, document, version)
}

type searchFixture struct {
	t      *testing.T
	ctx    context.Context
	images *imageusecase.ImageUsecaseImpl
	search *interruptedSearch
	id     int64
	client *elasticsearch.Client
}

func newSearchFixture(t *testing.T) *searchFixture {
	t.Helper()
	if !config.SearchProbeEnabled() {
		t.Skip("requires the disposable Elasticsearch probe")
	}
	ctx, u := imageFixture(t)
	client, err := elasticsearch.NewClient(elasticsearch.Config{Addresses: []string{"http://127.0.0.1:39200"}})
	require.NoError(t, err)
	index := &interruptedSearch{ImageSearch: search.NewImageSearch(client)}
	u.ImageSearch = index
	u.MediaUsecase = testkit.MediaSigner()
	u.HashtagUsecase = &mock.HashtagUsecaseMock{
		SyncImageHashtagsFunc:   func(context.Context, *gorm.DB, dto.SyncImageHashtagsRequest) error { return nil },
		RemoveImageHashtagsFunc: func(context.Context, *gorm.DB, dto.RemoveImageHashtagsRequest) error { return nil },
	}
	u.ImageTagRepository = &mock.ImageTagRepositoryMock{DeleteByImageIDFunc: func(context.Context, *gorm.DB, int64) error { return nil }}
	u.NotifUsecase = &mock.NotifUsecaseMock{SyncTagsFunc: func(context.Context, dto.SyncNotificationTagsRequest) error { return nil }}

	// The reason the id comes from the clock is because every run shares one search index.
	image := entity.Image{ID: time.Now().UnixMicro(), UserID: 7, Caption: "first zebra", URL: "fixture-search"}
	require.NoError(t, u.DB.Create(&image).Error)
	f := &searchFixture{t: t, ctx: ctx, images: u, search: index, id: image.ID, client: client}
	t.Cleanup(func() {
		require.NoError(t, index.DeleteImage(context.Background(), image.ID, time.Now().Add(2*time.Hour).UnixMicro()))
	})
	return f
}

func (f *searchFixture) sync() {
	f.t.Helper()
	require.NoError(f.t, f.images.SyncImageToElasticsearch(f.ctx, dto.SyncImageToElasticsearchRequest{ID: f.id}))
}

func (f *searchFixture) refresh() {
	f.t.Helper()
	res, err := f.client.Indices.Refresh(f.client.Indices.Refresh.WithIndex(indexname.Images))
	require.NoError(f.t, err)
	require.False(f.t, res.IsError(), res.String())
	require.NoError(f.t, res.Body.Close())
}

// indexed reports the raw index state; visible reports what the API returns.
func (f *searchFixture) indexed() bool {
	f.t.Helper()
	f.refresh()
	hits := entity.ImageList{}
	require.NoError(f.t, f.search.SearchImages(f.ctx, &hits, time.Time{}, 0, 100))
	for _, hit := range hits {
		if hit.ID == f.id {
			return true
		}
	}
	return false
}

func (f *searchFixture) visible(query string) *dto.ImageResponse {
	f.t.Helper()
	f.refresh()
	res, err := f.images.SearchImages(f.ctx, dto.SearchImagesRequest{Query: query})
	require.NoError(f.t, err)
	var found *dto.ImageResponse
	for i := range res.Data {
		if res.Data[i].ID == f.id {
			require.Nil(f.t, found, "one image must appear once")
			found = &res.Data[i]
		}
	}
	return found
}

func TestSearchDeletionElasticsearch(t *testing.T) {
	f := newSearchFixture(t)
	f.sync()
	require.NotNil(t, f.visible("zebra"))

	rollback := errors.New("rollback")
	err := f.images.DB.Transaction(func(tx *gorm.DB) error {
		failing := *f.images
		failing.DB = tx
		require.NoError(t, failing.DeleteImage(f.ctx, dto.DeleteImageRequest{ID: f.id}))
		return rollback
	})
	require.ErrorIs(t, err, rollback)
	require.NotNil(t, f.visible("zebra"), "a rolled back deletion must keep the search result")

	f.search.beforeIndex = func() {
		require.NoError(t, f.images.DeleteImage(f.ctx, dto.DeleteImageRequest{ID: f.id}))
		require.True(t, f.indexed())
		require.Nil(t, f.visible("zebra"), "a deleted image must be hidden before the index catches up")
	}
	f.sync()
	require.False(t, f.indexed(), "the interrupted index write must converge to deletion")
	f.sync()
	require.False(t, f.indexed())
}

func TestSearchFollowsEditsElasticsearch(t *testing.T) {
	f := newSearchFixture(t)
	edit := func(caption string) {
		t.Helper()
		require.NoError(t, f.images.UpdateImage(f.ctx, dto.UpdateImageRequest{ID: f.id, Caption: caption}))
	}

	edit("second walrus")
	f.sync()
	require.Nil(t, f.visible("zebra"), "an edit before the first indexing must win")
	require.NotNil(t, f.visible("walrus"))

	// The reason the row moves into the future is because another server's clock can be ahead.
	require.NoError(t, f.images.DB.Exec("UPDATE images SET updated_at = now() + interval '1 hour' WHERE id = ?", f.id).Error)
	f.sync()
	f.search.beforeIndex = func() { edit("third ocelot") }
	f.sync()
	require.Nil(t, f.visible("walrus"))
	require.NotNil(t, f.visible("ocelot"))

	require.NoError(t, f.images.DB.Create(&entity.Like{ID: 1, UserID: 8, ImageID: f.id}).Error)
	require.NoError(t, f.images.DB.Create(&entity.Comment{ID: 9, UserID: 8, ImageID: f.id, Comment: "hi"}).Error)
	require.NoError(t, f.images.ImageRepository.IncrementLikeCountByID(f.ctx, f.images.DB, f.id, 1))
	require.NoError(t, f.images.ImageRepository.IncrementCommentCountByID(f.ctx, f.images.DB, f.id, 1))
	for range 2 {
		found := f.visible("ocelot")
		require.NotNil(t, found)
		require.Equal(t, "third ocelot", found.Caption)
		require.Equal(t, 1, found.LikeCount)
		require.Equal(t, 1, found.CommentCount)
		f.sync()
	}

	var queued int64
	require.NoError(t, f.images.DB.Model(&entity.Outbox{}).Where("topic = ?", topic.ImageUpdated.Primary).Count(&queued).Error)
	require.Equal(t, int64(2), queued)
}

func TestSearchResyncMigrationPostgres(t *testing.T) {
	_, u := imageFixture(t)
	created := time.Now().Add(-time.Hour)
	deleted := gorm.DeletedAt{Time: created, Valid: true}
	for _, image := range []entity.Image{
		{ID: 10, URL: "a", CreatedAt: created, UpdatedAt: created},
		{ID: 11, URL: "b", CreatedAt: created, UpdatedAt: created.Add(time.Minute)},
		{ID: 12, URL: "c", CreatedAt: created, UpdatedAt: created, DeletedAt: deleted},
	} {
		require.NoError(t, u.DB.Create(&image).Error)
	}
	migration, err := os.ReadFile("../../db/migrations/20261228230000_resync_changed_images_to_search.sql")
	require.NoError(t, err)
	up, _, ok := strings.Cut(string(migration), "-- +migrate Down")
	require.True(t, ok)
	require.NoError(t, u.DB.Exec(up).Error)

	var rows []entity.Outbox
	require.NoError(t, u.DB.Where("key IN ?", []string{"10", "11", "12"}).Order("key").Find(&rows).Error)
	require.Len(t, rows, 2)
	for i, id := range []int64{11, 12} {
		var event dto.ImageUpdatedEvent
		require.NoError(t, json.Unmarshal(rows[i].Payload, &event))
		require.Equal(t, id, event.ID)
		require.Equal(t, topic.ImageUpdated.Primary, rows[i].Topic)
		require.Equal(t, entity.OutboxStatusPending, rows[i].Status)
	}
}

func TestCaptionPagesElasticsearch(t *testing.T) {
	f := newSearchFixture(t)
	base := time.Now().Truncate(time.Microsecond)
	next := f.id
	add := func(caption string, at time.Time) int64 {
		t.Helper()
		next++
		image := entity.Image{ID: next, UserID: 7, URL: fmt.Sprint("page-", next), CreatedAt: at, Caption: caption}
		require.NoError(t, f.images.DB.Create(&image).Error)
		require.NoError(t, f.images.SyncImageToElasticsearch(f.ctx, dto.SyncImageToElasticsearchRequest{ID: image.ID}))
		t.Cleanup(func() {
			require.NoError(t, f.search.DeleteImage(context.Background(), image.ID, time.Now().UnixMicro()+1))
		})
		return image.ID
	}
	// The reason older images match more words is because their higher score must reverse the time order.
	captions := []string{"quokka island sunset", "quokka island", "quokka island beach day", "quokka", "quokka alone", "quokka on a long and quiet road", "quoka"}
	for i, caption := range captions {
		add(caption, base.Add(time.Duration(i/2)*time.Second))
	}
	first := next - int64(len(captions)) + 1
	f.refresh()
	read := func(limit int, between func()) (ids []int64) {
		t.Helper()
		page := dto.PageRequest{Limit: limit}
		for range 30 {
			res, err := f.images.SearchImages(f.ctx, dto.SearchImagesRequest{Query: "Quokka island", Page: page})
			require.NoError(t, err)
			for _, image := range res.Data {
				if image.ID < first+int64(len(captions)) {
					ids = append(ids, image.ID)
				}
			}
			if res.NextCursor == "" {
				return ids
			}
			page.Cursor = res.NextCursor
			between()
		}
		t.Fatal("pagination did not end")
		return nil
	}
	full := read(100, func() {})
	want := []int64{first + 1, first + 2, first, first + 5, first + 4, first + 3, first + 6}
	require.Equal(t, want, full)
	for _, limit := range []int{1, 2, 3} {
		require.Equal(t, full, read(limit, func() {}), "page size %d", limit)
	}
	// The reason uploads happen between pages is because relevance scores that depend on other documents would move the remaining matches.
	uploads := 0
	require.Equal(t, full, read(1, func() {
		uploads++
		if uploads <= 4 {
			add(strings.Repeat("quokka ", uploads)+"island", base.Add(time.Minute))
			f.refresh()
		}
	}))
	require.Greater(t, uploads, 4)
}
