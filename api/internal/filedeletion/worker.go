package filedeletion

import (
	"context"
	"time"

	"foodshop/api/internal/storage"
)

const (
	defaultPollInterval  = 30 * time.Second
	defaultLeaseDuration = 5 * time.Minute
	defaultBatchLimit    = 100
	safeRemovalError     = "file removal failed"
)

type Outbox interface {
	ReserveNext(context.Context, time.Duration) (*Task, error)
	MarkProcessed(context.Context, int64) error
	MarkFailed(context.Context, int64, time.Time, string) error
}

type ImageRemover interface {
	Remove(context.Context, string) error
}

type productImageFamilyRemover interface {
	RemoveProductImageFamily(context.Context, string) error
}

type Logger interface {
	Printf(string, ...any)
}

type Worker struct {
	outbox       Outbox
	storage      ImageRemover
	logger       Logger
	now          func() time.Time
	pollInterval time.Duration
	lease        time.Duration
	batchLimit   int
}

func NewWorker(outbox Outbox, storage ImageRemover, logger Logger) *Worker {
	return &Worker{outbox: outbox, storage: storage, logger: logger, now: time.Now,
		pollInterval: defaultPollInterval, lease: defaultLeaseDuration, batchLimit: defaultBatchLimit}
}

// RetryDelay est pure : les tests vérifient le calendrier sans attendre. Après
// cinq échecs, le retry reste plafonné à six heures et la tâche n'est jamais perdue.
func RetryDelay(failureNumber int) time.Duration {
	switch failureNumber {
	case 1:
		return time.Minute
	case 2:
		return 5 * time.Minute
	case 3:
		return 15 * time.Minute
	case 4:
		return time.Hour
	default:
		return 6 * time.Hour
	}
}

// ProcessOne réserve avant de toucher le filesystem. Remove est idempotent : un
// fichier déjà absent est un succès. Une erreur filesystem correctement persistée
// compte comme un travail effectué pour ce cycle et ne stoppe pas le worker.
func (w *Worker) ProcessOne(ctx context.Context) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	task, err := w.outbox.ReserveNext(ctx, w.lease)
	if err != nil || task == nil {
		return false, err
	}
	if err := w.remove(ctx, task.StorageKey); err != nil {
		nextAttempt := w.now().Add(RetryDelay(task.AttemptCount + 1))
		if markErr := w.outbox.MarkFailed(ctx, task.ID, nextAttempt, safeRemovalError); markErr != nil {
			return true, markErr
		}
		w.log("suppression de fichier impossible ; nouvelle tentative planifiée")
		return true, nil
	}
	if err := w.outbox.MarkProcessed(ctx, task.ID); err != nil {
		return true, err
	}
	return true, nil
}

// Les tâches historiques contiennent la clé originale. Lorsqu'elle décrit une
// image Product canonique, le même événement supprime aussi sa variante 320.
// Les autres namespaces (logos, documents) conservent la suppression unitaire.
func (w *Worker) remove(ctx context.Context, key string) error {
	if familyStore, ok := w.storage.(productImageFamilyRemover); ok {
		if _, err := storage.ProductThumbnailKey(key); err == nil {
			return familyStore.RemoveProductImageFamily(ctx, key)
		}
	}
	return w.storage.Remove(ctx, key)
}

func (w *Worker) processCycle(ctx context.Context) error {
	for count := 0; count < w.batchLimit; count++ {
		processed, err := w.ProcessOne(ctx)
		if err != nil {
			return err
		}
		if !processed {
			return nil
		}
	}
	return nil
}

// Run traite au plus cent tâches par cycle, puis attend le ticker. Une erreur DB
// arrête seulement le cycle : le lease expirera et le prochain tick réessaiera.
func (w *Worker) Run(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	if err := w.processCycle(ctx); err != nil && ctx.Err() == nil {
		w.log("erreur du worker de suppression ; nouvelle tentative au prochain cycle")
	}
	ticker := time.NewTicker(w.pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := w.processCycle(ctx); err != nil && ctx.Err() == nil {
				w.log("erreur du worker de suppression ; nouvelle tentative au prochain cycle")
			}
		}
	}
}

func (w *Worker) log(message string) {
	if w.logger != nil {
		w.logger.Printf("file deletion worker: %s", message)
	}
}
