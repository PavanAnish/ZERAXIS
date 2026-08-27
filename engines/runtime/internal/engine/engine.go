package engine

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/pavanvanish/zeraxis/engines/runtime/internal/collector"
	"github.com/pavanvanish/zeraxis/engines/runtime/internal/normalizer"
	"github.com/pavanvanish/zeraxis/engines/runtime/internal/repository"
	"github.com/pavanvanish/zeraxis/engines/runtime/internal/resolver"
	"github.com/pavanvanish/zeraxis/pkg/events"
)

// Engine is the main runtime monitoring processing loop.
type Engine struct {
	tailer     *collector.Tailer
	normalizer *normalizer.Normalizer
	repo       *repository.Postgres
	publisher  events.Publisher
	resolver   *resolver.Resolver

	normalized atomic.Int64
	persisted  atomic.Int64
	published  atomic.Int64
}

// NewEngine creates a new runtime engine.
func NewEngine(tailer *collector.Tailer, norm *normalizer.Normalizer, repo *repository.Postgres, pub events.Publisher, res *resolver.Resolver) *Engine {
	return &Engine{
		tailer:     tailer,
		normalizer: norm,
		repo:       repo,
		publisher:  pub,
		resolver:   res,
	}
}

// Stats returns current engine statistics.
func (e *Engine) Stats() map[string]int64 {
	return map[string]int64{
		"events_received":   e.tailer.Received(),
		"events_normalized": e.normalized.Load(),
		"events_persisted":  e.persisted.Load(),
		"events_published":  e.published.Load(),
		"events_dropped":    e.tailer.Dropped(),
		"events_unresolved": e.resolver.Unresolved(),
	}
}

// Run starts the engine processing loop. Blocks until context is cancelled.
func (e *Engine) Run(ctx context.Context) {
	slog.Info("Runtime engine started")

	// Periodically evict expired cache entries
	go func() {
		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				e.resolver.EvictExpired()
			}
		}
	}()

	for raw := range e.tailer.Events() {
		if ctx.Err() != nil {
			return
		}
		e.processEvent(ctx, &raw)
	}

	slog.Info("Runtime engine stopped", "stats", e.Stats())
}

func (e *Engine) processEvent(ctx context.Context, raw *collector.RawFalcoEvent) {
	// Normalize
	evt := e.normalizer.Normalize(ctx, raw)
	if evt == nil {
		return
	}
	e.normalized.Add(1)

	// Validate
	if err := evt.Validate(); err != nil {
		slog.Error("Invalid runtime event", "error", err, "event_type", evt.EventType)
		return
	}

	// Persist to PostgreSQL first (durable truth)
	eventBytes, err := json.Marshal(evt)
	if err != nil {
		slog.Error("Failed to marshal event", "error", err)
		return
	}

	if err := e.repo.InsertUnifiedEvent(ctx, eventBytes); err != nil {
		slog.Error("Failed to persist runtime event to PostgreSQL",
			"error", err,
			"event_id", evt.EventID,
			"event_type", evt.EventType,
		)
		// Do NOT publish to NATS if PostgreSQL fails
		return
	}
	e.persisted.Add(1)

	// Publish to NATS (best-effort transport)
	if err := e.publisher.Publish(ctx, evt); err != nil {
		slog.Error("Failed to publish runtime event to NATS",
			"error", err,
			"event_id", evt.EventID,
			"event_type", evt.EventType,
		)
		// PostgreSQL is the durable truth — continue
	} else {
		e.published.Add(1)
	}

	slog.Info("Runtime event processed",
		"event_id", evt.EventID,
		"event_type", evt.EventType,
		"asset_id", evt.AssetID,
		"image_digest", evt.ImageDigest,
		"subject", evt.Subject,
	)
}
