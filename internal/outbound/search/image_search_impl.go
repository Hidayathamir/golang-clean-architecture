package search

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/constant/indexname"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/logkit"
	"github.com/Hidayathamir/golang-clean-architecture/pkg/pagination"
)

// IndexImage writes the single search document of an image. An older version
// than the stored one is ignored, so replays and late writes are harmless.
func (i *ImageSearchImpl) IndexImage(ctx context.Context, document *dto.ImageDocument, version int64) error {
	jsonByte, err := json.Marshal(document)
	if err != nil {
		return errkit.AddFuncName(err, "search.(*ImageSearchImpl).IndexImage")
	}

	res, err := i.client.Index(
		indexname.Images,
		bytes.NewReader(jsonByte),
		i.client.Index.WithContext(ctx),
		i.client.Index.WithDocumentID(strconv.FormatInt(document.ID, 10)),
		i.client.Index.WithVersion(int(version)),
		i.client.Index.WithVersionType("external_gte"),
	)
	if err != nil {
		return errkit.AddFuncName(err, "search.(*ImageSearchImpl).IndexImage")
	}
	defer logkit.LogIfErrForDeferContext(ctx, res.Body.Close)

	if res.IsError() && res.StatusCode != http.StatusConflict {
		err := errors.New(res.String())
		err = errkit.Wrap(err, "indexing error")
		return errkit.AddFuncName(err, "search.(*ImageSearchImpl).IndexImage")
	}

	err = i.deleteLegacyDocuments(ctx, document.ID)
	if err != nil {
		return errkit.AddFuncName(err, "search.(*ImageSearchImpl).IndexImage")
	}

	return nil
}

// DeleteImage removes the search document of an image unless a newer version
// is stored. Deleting an absent document succeeds.
func (i *ImageSearchImpl) DeleteImage(ctx context.Context, id int64, version int64) error {
	res, err := i.client.Delete(
		indexname.Images,
		strconv.FormatInt(id, 10),
		i.client.Delete.WithContext(ctx),
		i.client.Delete.WithVersion(int(version)),
		i.client.Delete.WithVersionType("external_gte"),
	)
	if err != nil {
		return errkit.AddFuncName(err, "search.(*ImageSearchImpl).DeleteImage")
	}
	defer logkit.LogIfErrForDeferContext(ctx, res.Body.Close)

	if res.IsError() && res.StatusCode != http.StatusNotFound && res.StatusCode != http.StatusConflict {
		err := errors.New(res.String())
		err = errkit.Wrap(err, "delete error")
		return errkit.AddFuncName(err, "search.(*ImageSearchImpl).DeleteImage")
	}

	err = i.deleteLegacyDocuments(ctx, id)
	if err != nil {
		return errkit.AddFuncName(err, "search.(*ImageSearchImpl).DeleteImage")
	}

	return nil
}

// deleteLegacyDocuments removes documents of the image that were written
// before the image id became the document id.
func (i *ImageSearchImpl) deleteLegacyDocuments(ctx context.Context, id int64) error {
	body := map[string]any{
		"query": map[string]any{
			"bool": map[string]any{
				"filter":   map[string]any{"term": map[string]any{"id": id}},
				"must_not": map[string]any{"ids": map[string]any{"values": []string{strconv.FormatInt(id, 10)}}},
			},
		},
	}
	bodyByte, err := json.Marshal(body)
	if err != nil {
		return errkit.AddFuncName(err, "search.(*ImageSearchImpl).deleteLegacyDocuments")
	}

	res, err := i.client.DeleteByQuery(
		[]string{indexname.Images},
		bytes.NewReader(bodyByte),
		i.client.DeleteByQuery.WithContext(ctx),
		i.client.DeleteByQuery.WithIgnoreUnavailable(true),
		i.client.DeleteByQuery.WithConflicts("proceed"),
	)
	if err != nil {
		return errkit.AddFuncName(err, "search.(*ImageSearchImpl).deleteLegacyDocuments")
	}
	defer logkit.LogIfErrForDeferContext(ctx, res.Body.Close)

	if res.IsError() {
		err := errors.New(res.String())
		err = errkit.Wrap(err, "delete by query error")
		return errkit.AddFuncName(err, "search.(*ImageSearchImpl).deleteLegacyDocuments")
	}

	return nil
}

// searchHit is one Elasticsearch hit. Score is 0 when the sort ignores it.
type searchHit struct {
	Score  float64           `json:"_score"`
	Source dto.ImageDocument `json:"_source"`
}

type searchResponse struct {
	Hits struct {
		Hits []searchHit `json:"hits"`
	} `json:"hits"`
}

func (i *ImageSearchImpl) SearchImages(ctx context.Context, imageList *entity.ImageList, cursorCreatedAt time.Time, cursorID int64, limit int) error {
	body := map[string]any{
		"size": limit,
		"sort": newestFirstSortClause(),
	}
	if cursorID > 0 {
		body["query"] = keysetCursorQuery(cursorCreatedAt, cursorID)
	}

	hits, err := i.search(ctx, body)
	if err != nil {
		return errkit.AddFuncName(err, "search.(*ImageSearchImpl).SearchImages")
	}
	for _, hit := range hits {
		*imageList = append(*imageList, hit.image())
	}

	return nil
}

func (i *ImageSearchImpl) SearchImagesByCaption(ctx context.Context, hitList *entity.ImageHitList, query string, after pagination.Cursor, limit int) error {
	filter := []any{
		map[string]any{
			"multi_match": map[string]any{
				"query":     query,
				"fields":    []any{"caption", "caption.keyword"},
				"type":      "best_fields",
				"fuzziness": "AUTO",
			},
		},
	}
	body := map[string]any{
		"size": limit,
		"query": map[string]any{
			"bool": map[string]any{
				"must": filter,
			},
		},
		"sort": []any{
			map[string]any{"_score": map[string]any{"order": "desc"}},
			map[string]any{"created_at": map[string]any{"order": "desc", "unmapped_type": "date"}},
			map[string]any{"id": map[string]any{"order": "desc", "unmapped_type": "long"}},
		},
	}

	if after.ID > 0 {
		// The reason the full sort position is sent is because results are ordered by score first, so time and id alone would skip or repeat matches.
		body["search_after"] = []any{after.Score, after.CreatedAt.UnixMilli(), after.ID}
	}

	hits, err := i.search(ctx, body)
	if err != nil {
		return errkit.AddFuncName(err, "search.(*ImageSearchImpl).SearchImagesByCaption")
	}
	for _, hit := range hits {
		*hitList = append(*hitList, entity.ImageHit{Image: hit.image(), Score: hit.Score})
	}

	return nil
}

func newestFirstSortClause() []any {
	return []any{
		map[string]any{"created_at": map[string]any{"order": "desc", "unmapped_type": "date"}},
		map[string]any{"id": map[string]any{"order": "desc", "unmapped_type": "long"}},
	}
}

func keysetCursorQuery(cursorCreatedAt time.Time, cursorID int64) map[string]any {
	return map[string]any{
		"bool": map[string]any{
			"should": []any{
				map[string]any{"range": map[string]any{"created_at": map[string]any{"lt": cursorCreatedAt}}},
				map[string]any{
					"bool": map[string]any{
						"must": []any{
							map[string]any{"term": map[string]any{"created_at": cursorCreatedAt}},
							map[string]any{"range": map[string]any{"id": map[string]any{"lt": cursorID}}},
						},
					},
				},
			},
			"minimum_should_match": 1,
		},
	}
}

func (i *ImageSearchImpl) search(ctx context.Context, body map[string]any) ([]searchHit, error) {
	bodyByte, err := json.Marshal(body)
	if err != nil {
		return nil, errkit.AddFuncName(err, "search.(*ImageSearchImpl).search")
	}

	res, err := i.client.Search(
		i.client.Search.WithContext(ctx),
		i.client.Search.WithIndex(indexname.Images),
		// The reason a missing index is ignored is because a fresh environment has none until the first image is synced.
		i.client.Search.WithIgnoreUnavailable(true),
		i.client.Search.WithBody(bytes.NewReader(bodyByte)),
	)
	if err != nil {
		return nil, errkit.AddFuncName(err, "search.(*ImageSearchImpl).search")
	}
	defer logkit.LogIfErrForDeferContext(ctx, res.Body.Close)

	if res.IsError() {
		err := errors.New(res.String())
		err = errkit.Wrap(err, "search error")
		return nil, errkit.AddFuncName(err, "search.(*ImageSearchImpl).search")
	}

	var parsed searchResponse
	err = json.NewDecoder(res.Body).Decode(&parsed)
	if err != nil {
		return nil, errkit.AddFuncName(err, "search.(*ImageSearchImpl).search")
	}

	return parsed.Hits.Hits, nil
}

func (h searchHit) image() entity.Image {
	return entity.Image{
		ID:           h.Source.ID,
		UserID:       h.Source.UserID,
		Caption:      h.Source.Caption,
		URL:          h.Source.URL,
		LikeCount:    h.Source.LikeCount,
		CommentCount: h.Source.CommentCount,
		CreatedAt:    h.Source.CreatedAt,
		UpdatedAt:    h.Source.UpdatedAt,
		DeletedAt:    h.Source.DeletedAt,
	}
}
