package service

import (
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/suanova/medrouter/internal/model"
)

// AuditService persists request-level usage records. Writes are queued and
// flushed in batches so recording never slows a request or a download stream;
// when the queue is full, new events are dropped rather than blocking.
type AuditService struct {
	mu      sync.RWMutex
	closed  bool
	queue   chan model.AuditLog
	wg      sync.WaitGroup
	dropped atomic.Int64
}

const (
	auditQueueSize   = 2048
	auditBatchSize   = 64
	auditFlushPeriod = time.Second
)

// NewAuditService starts the background writer.
func NewAuditService() *AuditService {
	s := &AuditService{
		queue: make(chan model.AuditLog, auditQueueSize),
	}
	s.wg.Add(1)
	go s.run()
	return s
}

// Record queues one audit entry. A nil service or a closed service is a no-op,
// which keeps handlers and tests simple when auditing is off. All string
// fields pass through sanitizeAuditEntry so one malformed event (NUL bytes,
// invalid UTF-8, overlong fields) cannot fail the whole batch insert.
func (s *AuditService) Record(entry model.AuditLog) {
	if s == nil {
		return
	}
	sanitizeAuditEntry(&entry)
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return
	}
	select {
	case s.queue <- entry:
	default:
		s.dropped.Add(1)
	}
}

func sanitizeAuditEntry(entry *model.AuditLog) {
	entry.Kind = cleanAuditString(entry.Kind, 16)
	entry.Username = cleanAuditString(entry.Username, 32)
	entry.Method = cleanAuditString(entry.Method, 8)
	entry.Path = cleanAuditString(entry.Path, 512)
	entry.Target = cleanAuditString(entry.Target, 255)
	entry.IP = cleanAuditString(entry.IP, 64)
	entry.UserAgent = cleanAuditString(entry.UserAgent, 255)
	entry.Referrer = cleanAuditString(entry.Referrer, 512)
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now().UTC()
	}
}

func cleanAuditString(raw string, max int) string {
	raw = strings.ToValidUTF8(raw, "")
	raw = strings.ReplaceAll(raw, "\x00", "")
	runes := []rune(raw)
	if len(runes) > max {
		raw = string(runes[:max])
	}
	return raw
}

// Close stops accepting events, flushes what is queued and waits for the
// writer. It is safe to call more than once.
func (s *AuditService) Close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	close(s.queue)
	s.mu.Unlock()
	s.wg.Wait()
	if dropped := s.dropped.Load(); dropped > 0 {
		log.Printf("WARN audit: dropped %d event(s) because the write queue was full", dropped)
	}
}

func (s *AuditService) run() {
	defer s.wg.Done()
	batch := make([]model.AuditLog, 0, auditBatchSize)
	timer := time.NewTimer(auditFlushPeriod)
	defer timer.Stop()

	flush := func() {
		if len(batch) == 0 {
			return
		}
		if model.DB != nil {
			if err := model.DB.Create(&batch).Error; err != nil {
				log.Printf("WARN audit: failed to write %d event(s): %v", len(batch), err)
				// Retry one by one so a single rejected row cannot drop the
				// rest of the batch.
				for i := range batch {
					if err := model.DB.Create(&batch[i]).Error; err != nil {
						log.Printf("WARN audit: dropped event: %v", err)
					}
				}
			}
		}
		batch = batch[:0]
	}

	for {
		select {
		case entry, ok := <-s.queue:
			if !ok {
				flush()
				return
			}
			batch = append(batch, entry)
			if len(batch) >= auditBatchSize {
				flush()
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				timer.Reset(auditFlushPeriod)
			}
		case <-timer.C:
			flush()
			timer.Reset(auditFlushPeriod)
		}
	}
}

// AuditFilter narrows the admin audit listing.
type AuditFilter struct {
	UserID   *int64
	Kind     string
	Query    string
	From     *time.Time
	To       *time.Time
	Page     int
	PageSize int
}

// ListAudit returns audit events newest first along with the total matching
// count.
func (s *AuditService) ListAudit(filter AuditFilter) ([]model.AuditLog, int64, error) {
	if s == nil || model.DB == nil {
		return []model.AuditLog{}, 0, nil
	}
	tx := model.DB.Model(&model.AuditLog{})
	if filter.UserID != nil {
		tx = tx.Where("user_id = ?", *filter.UserID)
	}
	if filter.Kind != "" {
		tx = tx.Where("kind = ?", filter.Kind)
	}
	if q := strings.TrimSpace(filter.Query); q != "" {
		like := "%" + escapeAuditLike(strings.ToLower(q)) + "%"
		tx = tx.Where("(LOWER(path) LIKE ? ESCAPE '\\' OR LOWER(target) LIKE ? ESCAPE '\\' OR LOWER(username) LIKE ? ESCAPE '\\')", like, like, like)
	}
	if filter.From != nil {
		tx = tx.Where("created_at >= ?", *filter.From)
	}
	if filter.To != nil {
		tx = tx.Where("created_at < ?", *filter.To)
	}

	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	page := filter.Page
	if page < 1 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize <= 0 {
		pageSize = 50
	}
	if pageSize > 200 {
		pageSize = 200
	}
	var rows []model.AuditLog
	err := tx.Order("created_at DESC, id DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	if rows == nil {
		rows = []model.AuditLog{}
	}
	return rows, total, nil
}

func escapeAuditLike(raw string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(raw)
}
