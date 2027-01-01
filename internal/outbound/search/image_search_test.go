package search_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/config"
	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/internal/outbound/search"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/indexname"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/pagination"
	"github.com/elastic/go-elasticsearch/v8"
	"github.com/stretchr/testify/require"
)

func fakeElasticsearch(t *testing.T, status int, requests *[]string) search.ImageSearch {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*requests = append(*requests, r.Method+" "+r.URL.RequestURI())
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Elastic-Product", "Elasticsearch")
		if r.Method == http.MethodPost {
			_, _ = w.Write([]byte(`{"deleted":0}`))
			return
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)
	client, err := elasticsearch.NewClient(elasticsearch.Config{Addresses: []string{srv.URL}})
	require.NoError(t, err)
	return search.NewImageSearch(client)
}

func TestImageSearchImpl_WritesOneVersionedDocument(t *testing.T) {
	var requests []string
	images := fakeElasticsearch(t, http.StatusOK, &requests)

	require.NoError(t, images.IndexImage(context.Background(), &dto.ImageDocument{ID: 76}, 5))
	require.NoError(t, images.DeleteImage(context.Background(), 76, 6))

	legacy := "POST /images/_delete_by_query?conflicts=proceed&ignore_unavailable=true"
	require.Equal(t, []string{
		"PUT /images/_doc/76?version=5&version_type=external_gte", legacy,
		"DELETE /images/_doc/76?version=6&version_type=external_gte", legacy,
	}, requests)
}

func TestImageSearchImpl_WriteStatus(t *testing.T) {
	for status, ok := range map[int]bool{http.StatusConflict: true, http.StatusNotFound: true, http.StatusInternalServerError: false} {
		var requests []string
		err := fakeElasticsearch(t, status, &requests).DeleteImage(context.Background(), 76, 1)
		require.Equal(t, ok, err == nil, "delete %d", status)
	}
	for status, ok := range map[int]bool{http.StatusConflict: true, http.StatusNotFound: false, http.StatusInternalServerError: false} {
		var requests []string
		err := fakeElasticsearch(t, status, &requests).IndexImage(context.Background(), &dto.ImageDocument{ID: 76}, 1)
		require.Equal(t, ok, err == nil, "index %d", status)
	}
}

// TestImageSearchElasticsearch verifies replay, ordering and legacy cleanup
// against the disposable Elasticsearch.
func TestImageSearchElasticsearch(t *testing.T) {
	if !config.SearchProbeEnabled() {
		t.Skip("requires the disposable Elasticsearch probe")
	}
	client, err := elasticsearch.NewClient(elasticsearch.Config{Addresses: []string{"http://127.0.0.1:19200"}})
	require.NoError(t, err)
	ctx := context.Background()
	// The reason versions start at the current time is because Elasticsearch remembers the deletion version of an earlier run.
	version := time.Now().UnixMicro()
	images := search.NewImageSearch(client)
	refresh := func() {
		res, err := client.Indices.Refresh(client.Indices.Refresh.WithIndex(indexname.Images))
		require.NoError(t, err)
		require.False(t, res.IsError(), res.String())
		require.NoError(t, res.Body.Close())
	}
	captions := func() []string {
		refresh()
		found := entity.ImageList{}
		require.NoError(t, images.SearchImages(ctx, &found, time.Time{}, 0, 100))
		got := []string{}
		for _, image := range found {
			if image.ID == 76 {
				got = append(got, image.Caption)
			}
		}
		return got
	}
	count := func() string {
		res, err := client.Count(client.Count.WithIndex(indexname.Images), client.Count.WithQuery("id:76"), client.Count.WithFilterPath("count"))
		require.NoError(t, err)
		defer func() { require.NoError(t, res.Body.Close()) }()
		var body bytes.Buffer
		_, err = body.ReadFrom(res.Body)
		require.NoError(t, err)
		return body.String()
	}

	res, err := client.Indices.Delete([]string{indexname.Images}, client.Indices.Delete.WithIgnoreUnavailable(true))
	require.NoError(t, err)
	require.False(t, res.IsError(), res.String())
	require.NoError(t, res.Body.Close())
	empty := entity.ImageList{}
	require.NoError(t, images.SearchImages(ctx, &empty, time.Time{}, 0, 10), "missing index")
	require.NoError(t, images.DeleteImage(ctx, 75, version))
	require.NoError(t, images.SearchImages(ctx, &empty, time.Now(), 9, 10), "index without mappings")
	none := entity.ImageHitList{}
	require.NoError(t, images.SearchImagesByCaption(ctx, &none, "zebra", pagination.Cursor{}, 10))
	require.NoError(t, images.SearchImagesByCaption(ctx, &none, "zebra", pagination.Cursor{CreatedAt: time.Now(), ID: 9, Score: 1}, 10))
	require.Empty(t, none)
	require.Empty(t, empty)

	for range 2 {
		res, err := client.Index(indexname.Images, bytes.NewReader([]byte(`{"id":76,"caption":"legacy","created_at":"2026-01-01T00:00:00Z"}`)))
		require.NoError(t, err)
		require.False(t, res.IsError(), res.String())
		require.NoError(t, res.Body.Close())
	}
	refresh()
	require.Equal(t, `{"count":2}`, count())
	require.Equal(t, []string{"legacy", "legacy"}, captions())

	for range 3 {
		require.NoError(t, images.IndexImage(ctx, &dto.ImageDocument{ID: 76, Caption: "new", CreatedAt: time.Now()}, version))
	}
	require.NoError(t, images.IndexImage(ctx, &dto.ImageDocument{ID: 76, Caption: "stale"}, version-1))
	require.Equal(t, []string{"new"}, captions())
	require.Equal(t, `{"count":1}`, count())

	require.NoError(t, images.DeleteImage(ctx, 76, version+1))
	require.NoError(t, images.DeleteImage(ctx, 76, version+1))
	require.NoError(t, images.IndexImage(ctx, &dto.ImageDocument{ID: 76, Caption: "late"}, version))
	require.Empty(t, captions())
	require.Equal(t, `{"count":0}`, count())
}
