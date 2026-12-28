package e2etest

import (
	"context"
	"encoding/json"
	"os/exec"
	"runtime"
	"testing"
	"time"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
	"github.com/Hidayathamir/golang-clean-architecture/internal/entity"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// stall is longer than the fixed waits that these helpers replaced.
const stall = 6 * time.Second

func workerConsumer(action string) ([]byte, error) {
	return exec.Command("timeout", "30", "docker", "compose", "-p", cfg.GetDatabaseName(),
		"-f", "../../docker-compose.yml", "-f", "../../docker-compose.e2e.yml", action, "workerconsumer").CombinedOutput()
}

// pauseConsumer freezes the real consumer process and returns its release.
func pauseConsumer(t *testing.T) func() {
	t.Helper()
	output, err := workerConsumer("pause")
	require.NoError(t, err, string(output))
	paused := true
	resume := func() {
		if !paused {
			return
		}
		paused = false
		output, err := workerConsumer("unpause")
		require.NoError(t, err, string(output))
	}
	t.Cleanup(resume)
	return resume
}

func TestCleanupWaitsForStalledConsumer(t *testing.T) {
	ClearAll()
	name := "stall" + uuid.NewString()[:8]
	_ = registerAndLoginUser(t, name, "rahasia12345", "Stall")
	user := getUserByUsername(t, name)
	image := entity.Image{UserID: user.ID, URL: "https://example.com/stall.jpg", Caption: "stall probe"}
	require.NoError(t, db.Create(&image).Error)
	WaitForAsyncEventsToDrain()

	resume := pauseConsumer(t)
	event, err := json.Marshal(dto.ImageLikedEvent{UserID: user.ID, ImageID: image.ID})
	require.NoError(t, err)
	record := produceWithKey(t, "image.liked", event, uuid.NewString())

	done := make(chan struct{})
	go func() {
		defer close(done)
		ClearAll()
	}()
	select {
	case <-done:
		require.Fail(t, "cleanup finished while the consumer was stalled")
	case <-time.After(stall):
	}
	var users, images int64
	require.NoError(t, db.Model(&entity.User{}).Where("id = ?", user.ID).Count(&users).Error)
	require.NoError(t, db.Model(&entity.Image{}).Where("id = ?", image.ID).Count(&images).Error)
	require.Equal(t, []int64{1, 1}, []int64{users, images}, "nothing may be deleted before processing ends")

	resume()
	select {
	case <-done:
	case <-time.After(60 * time.Second):
		require.Fail(t, "cleanup did not finish after the consumer resumed")
	}
	requireLikeDelivery(t, record)
	require.NoError(t, db.Model(&entity.User{}).Where("id = ?", user.ID).Count(&users).Error)
	require.Zero(t, users)
}

func TestDeliveryCheckWaitsForStalledConsumer(t *testing.T) {
	ClearAll()
	resume := pauseConsumer(t)
	event, err := json.Marshal(dto.ImageLikedEvent{UserID: 1, ImageID: 424242})
	require.NoError(t, err)
	key := uuid.NewString()
	started := time.Now()
	record := produceWithKey(t, "image.liked", event, key)
	resumed := make(chan struct{})
	go func() {
		defer close(resumed)
		time.Sleep(stall)
		resume()
	}()
	requireLikeDelivery(t, record)
	require.GreaterOrEqual(t, time.Since(started), stall, "the check passed before processing began")
	<-resumed
	require.Zero(t, countDedupeRows(t, key))
}

// failureRecorder accepts an assertion failure without failing the real test.
type failureRecorder struct{ failed bool }

func (r *failureRecorder) Errorf(string, ...any) { r.failed = true }
func (r *failureRecorder) FailNow()              { runtime.Goexit() }

func TestCountQueryErrorFailsTheTest(t *testing.T) {
	working := db
	t.Cleanup(func() { db = working })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	db = working.WithContext(ctx)
	for name, count := range map[string]func(require.TestingT){
		"notifications": func(t require.TestingT) { countLikeNotifications(t, 1) },
		"markers":       func(t require.TestingT) { countDedupeRows(t, "x") },
	} {
		recorder, done := &failureRecorder{}, make(chan struct{})
		go func() {
			defer close(done)
			count(recorder)
		}()
		<-done
		require.True(t, recorder.failed, "%s: a failed query must not look like zero rows", name)
	}
}
