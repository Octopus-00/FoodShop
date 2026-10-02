package filedeletion

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"strings"
	"testing"
	"time"

	"foodshop/api/internal/storage"
)

type outboxDouble struct {
	tasks         []*Task
	reserveErr    error
	processedIDs  []int64
	failedIDs     []int64
	failedAt      []time.Time
	failedMessage []string
	markError     error
}

func (o *outboxDouble) ReserveNext(context.Context, time.Duration) (*Task, error) {
	if o.reserveErr != nil {
		return nil, o.reserveErr
	}
	if len(o.tasks) == 0 {
		return nil, nil
	}
	task := o.tasks[0]
	o.tasks = o.tasks[1:]
	return task, nil
}
func (o *outboxDouble) MarkProcessed(_ context.Context, id int64) error {
	o.processedIDs = append(o.processedIDs, id)
	return o.markError
}
func (o *outboxDouble) MarkFailed(_ context.Context, id int64, at time.Time, message string) error {
	o.failedIDs = append(o.failedIDs, id)
	o.failedAt = append(o.failedAt, at)
	o.failedMessage = append(o.failedMessage, message)
	return o.markError
}

type removerDouble struct {
	keys       []string
	familyKeys []string
	err        error
}

type familyRemoverDouble struct{ removerDouble }

func (s *familyRemoverDouble) RemoveProductImageFamily(_ context.Context, key string) error {
	s.familyKeys = append(s.familyKeys, key)
	return s.err
}

func (s *removerDouble) Remove(_ context.Context, key string) error {
	s.keys = append(s.keys, key)
	return s.err
}

// Les fakes modélisent tâche absente, fichier déjà supprimé, échec Storage et erreur Outbox ; le
// worker doit planifier le retry et s'arrêter sur annulation sans perdre le lease.
func TestRetryDelay(t *testing.T) {
	tests := []struct {
		failure int
		want    time.Duration
	}{{1, time.Minute}, {2, 5 * time.Minute}, {3, 15 * time.Minute}, {4, time.Hour},
		{5, 6 * time.Hour}, {6, 6 * time.Hour}, {20, 6 * time.Hour}}
	for _, test := range tests {
		if got := RetryDelay(test.failure); got != test.want {
			t.Fatalf("échec %d : délai %s, attendu %s", test.failure, got, test.want)
		}
	}
}

func TestProcessOneSuccessAndEmpty(t *testing.T) {
	outbox := &outboxDouble{tasks: []*Task{{ID: 12, StorageKey: "products/12/a.jpg"}}}
	remover := &removerDouble{}
	worker := NewWorker(outbox, remover, nil)
	processed, err := worker.ProcessOne(context.Background())
	if err != nil || !processed || len(remover.keys) != 1 || remover.keys[0] != "products/12/a.jpg" ||
		len(outbox.processedIDs) != 1 || outbox.processedIDs[0] != 12 || len(outbox.failedIDs) != 0 {
		t.Fatal("traitement réussi incorrect")
	}
	processed, err = worker.ProcessOne(context.Background())
	if err != nil || processed {
		t.Fatal("queue vide incorrecte")
	}
}

func TestProcessOneRemovesCanonicalProductImageFamily(t *testing.T) {
	key := "products/12/0123456789abcdef0123456789abcdef.jpg"
	outbox := &outboxDouble{tasks: []*Task{{ID: 12, StorageKey: key}}}
	remover := &familyRemoverDouble{}
	processed, err := NewWorker(outbox, remover, nil).ProcessOne(context.Background())
	if err != nil || !processed || len(remover.familyKeys) != 1 || remover.familyKeys[0] != key || len(remover.keys) != 0 || len(outbox.processedIDs) != 1 {
		t.Fatal("famille Product non supprimée")
	}
}

func TestProcessOneKeepsSingleRemovalForOtherOrLegacyKeys(t *testing.T) {
	for _, key := range []string{"seller/logo.jpg", "products/12/legacy.jpg"} {
		outbox := &outboxDouble{tasks: []*Task{{ID: 12, StorageKey: key}}}
		remover := &familyRemoverDouble{}
		processed, err := NewWorker(outbox, remover, nil).ProcessOne(context.Background())
		if err != nil || !processed || len(remover.keys) != 1 || remover.keys[0] != key || len(remover.familyKeys) != 0 {
			t.Fatalf("suppression unitaire incorrecte pour %q", key)
		}
	}
}

func TestProcessOneStorageFailureIsSafelyScheduled(t *testing.T) {
	now := time.Date(2026, 9, 5, 10, 0, 0, 0, time.UTC)
	outbox := &outboxDouble{tasks: []*Task{{ID: 7, StorageKey: "products/1/a.jpg", AttemptCount: 1}}}
	remover := &removerDouble{err: errors.New("open /secret/storage/products/1/a.jpg: permission denied")}
	worker := NewWorker(outbox, remover, log.New(io.Discard, "", 0))
	worker.now = func() time.Time { return now }
	processed, err := worker.ProcessOne(context.Background())
	if err != nil || !processed || len(outbox.processedIDs) != 0 || len(outbox.failedIDs) != 1 {
		t.Fatal("échec filesystem mal traité")
	}
	if outbox.failedIDs[0] != 7 || !outbox.failedAt[0].Equal(now.Add(5*time.Minute)) ||
		outbox.failedMessage[0] != safeRemovalError {
		t.Fatal("retry ou message sûr incorrect")
	}
	if outbox.failedMessage[0] == remover.err.Error() {
		t.Fatal("message filesystem brut persisté")
	}
}

func TestProcessOneDatabaseErrors(t *testing.T) {
	reserveFailure := NewWorker(&outboxDouble{reserveErr: errors.New("db")}, &removerDouble{}, nil)
	if processed, err := reserveFailure.ProcessOne(context.Background()); err == nil || processed {
		t.Fatal("erreur ReserveNext masquée")
	}
	markFailure := &outboxDouble{tasks: []*Task{{ID: 1, StorageKey: "products/1/a.jpg"}}, markError: errors.New("db")}
	if processed, err := NewWorker(markFailure, &removerDouble{}, nil).ProcessOne(context.Background()); err == nil || !processed {
		t.Fatal("erreur MarkProcessed masquée")
	}
	failedMark := &outboxDouble{tasks: []*Task{{ID: 2, StorageKey: "products/2/a.jpg"}}, markError: errors.New("db")}
	if processed, err := NewWorker(failedMark, &removerDouble{err: errors.New("disk")}, nil).ProcessOne(context.Background()); err == nil || !processed {
		t.Fatal("erreur MarkFailed masquée")
	}
}

func TestProcessOneAlreadyAbsent(t *testing.T) {
	store, err := storage.NewLocalImageStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	outbox := &outboxDouble{tasks: []*Task{{ID: 19, StorageKey: "products/19/absent.png"}}}
	processed, err := NewWorker(outbox, store, nil).ProcessOne(context.Background())
	if err != nil || !processed || len(outbox.processedIDs) != 1 {
		t.Fatal("fichier déjà absent non terminé")
	}
}

func TestProcessOneHistoricalOriginalWithoutThumbnail(t *testing.T) {
	store, err := storage.NewLocalImageStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	key, err := store.Save(context.Background(), 19, ".jpg", strings.NewReader("historical original"))
	if err != nil {
		t.Fatal(err)
	}
	outbox := &outboxDouble{tasks: []*Task{{ID: 20, StorageKey: key}}}
	processed, err := NewWorker(outbox, store, nil).ProcessOne(context.Background())
	if err != nil || !processed || len(outbox.processedIDs) != 1 {
		t.Fatal("famille historique sans thumbnail non terminée")
	}
	if _, err = store.Open(context.Background(), key); err == nil {
		t.Fatal("original historique non supprimé")
	}
}

func TestProcessCycleQueueAndLimit(t *testing.T) {
	tasks := make([]*Task, 105)
	for i := range tasks {
		tasks[i] = &Task{ID: int64(i + 1), StorageKey: fmt.Sprintf("products/%d/a.jpg", i+1)}
	}
	outbox := &outboxDouble{tasks: tasks}
	worker := NewWorker(outbox, &removerDouble{}, nil)
	if err := worker.processCycle(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(outbox.processedIDs) != defaultBatchLimit || len(outbox.tasks) != 5 {
		t.Fatal("limite de batch non respectée")
	}
	if err := worker.processCycle(context.Background()); err != nil || len(outbox.processedIDs) != 105 {
		t.Fatal("queue restante non traitée")
	}
}

func TestRunStopsOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	outbox := &outboxDouble{}
	worker := NewWorker(outbox, &removerDouble{}, nil)
	worker.pollInterval = time.Hour
	done := make(chan struct{})
	go func() {
		worker.Run(ctx)
		close(done)
	}()
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run ne termine pas après annulation")
	}
}
