package sources

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/crocodilestick/calibre-web-go/internal/events"
	"github.com/google/uuid"
)

// DownloadJob representa uma transferência assíncrona na fila.
type DownloadJob struct {
	ID        string    `json:"id"`
	Source    string    `json:"source"`
	BookID    string    `json:"book_id"`
	Title     string    `json:"title"`
	Format    string    `json:"format,omitempty"`
	Status    string    `json:"status"` // "queued", "downloading", "completed", "failed"
	Progress  int       `json:"progress"`
	FilePath  string    `json:"file_path,omitempty"`
	Error     string    `json:"error,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// DownloadQueue gere downloads assíncronos para a pasta de ingestão com notificações SSE.
type DownloadQueue struct {
	mgr       *Manager
	ingestDir string
	mu        sync.RWMutex
	jobs      []*DownloadJob
	ch        chan *DownloadJob
}

// NewDownloadQueue cria uma fila de downloads com workers em background.
func NewDownloadQueue(mgr *Manager, ingestDir string, workers int) *DownloadQueue {
	if workers <= 0 {
		workers = 3
	}
	q := &DownloadQueue{
		mgr:       mgr,
		ingestDir: ingestDir,
		jobs:      make([]*DownloadJob, 0, 32),
		ch:        make(chan *DownloadJob, 100),
	}
	for i := 0; i < workers; i++ {
		go q.worker()
	}
	return q
}

// Enqueue adiciona um livro à fila de download assíncrona.
func (q *DownloadQueue) Enqueue(source, bookID, title, format string) *DownloadJob {
	now := time.Now()
	if title == "" {
		title = fmt.Sprintf("%s #%s", source, bookID)
	}
	job := &DownloadJob{
		ID:        uuid.NewString(),
		Source:    source,
		BookID:    bookID,
		Title:     title,
		Format:    format,
		Status:    "queued",
		Progress:  0,
		CreatedAt: now,
		UpdatedAt: now,
	}

	q.mu.Lock()
	q.jobs = append([]*DownloadJob{job}, q.jobs...)
	if len(q.jobs) > 50 {
		q.jobs = q.jobs[:50]
	}
	q.mu.Unlock()

	events.GetBroker().Broadcast("source.download", "Download em fila: "+job.Title, job)
	q.ch <- job
	return job
}

// List devolve os últimos trabalhos da fila.
func (q *DownloadQueue) List() []DownloadJob {
	q.mu.RLock()
	defer q.mu.RUnlock()
	out := make([]DownloadJob, len(q.jobs))
	for i, j := range q.jobs {
		out[i] = *j
	}
	return out
}

func (q *DownloadQueue) worker() {
	for job := range q.ch {
		q.updateJob(job, "downloading", 25, "", "")
		events.GetBroker().Broadcast("source.download", "A descarregar: "+job.Title, job)

		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		path, err := q.mgr.DownloadToDir(ctx, job.Source, job.BookID, q.ingestDir)
		cancel()

		if err != nil {
			q.updateJob(job, "failed", 0, "", err.Error())
			events.GetBroker().Broadcast("source.download", "Erro no download: "+job.Title, job)
		} else {
			q.updateJob(job, "completed", 100, path, "")
			events.GetBroker().Broadcast("source.download", "Download concluído (a ingerir): "+job.Title, job)
		}
	}
}

func (q *DownloadQueue) updateJob(job *DownloadJob, status string, progress int, filePath, errMsg string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	job.Status = status
	job.Progress = progress
	if filePath != "" {
		job.FilePath = filePath
	}
	job.Error = errMsg
	job.UpdatedAt = time.Now()
}
