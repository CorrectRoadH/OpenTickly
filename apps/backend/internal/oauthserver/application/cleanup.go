package application

import (
	"context"
	"time"

	"opentoggl/backend/apps/backend/internal/monitoring"
)

const cleanupInterval = time.Hour

// Cleanup deletes expired requests, codes and tokens, dead grants, expired
// CIMD cache entries, and DCR clients without a grant after 30 days. Every
// statement is an idempotent DELETE, so concurrent instances are safe.
func (service *Service) Cleanup(ctx context.Context) (CleanupResult, error) {
	return service.store.Cleanup(ctx, service.now())
}

// StartCleanupWorker runs Cleanup once now and then hourly until ctx ends.
func StartCleanupWorker(ctx context.Context, service *Service) {
	run := func() {
		_ = monitoring.TraceScheduler(ctx, "oauth_cleanup", func(taskCtx context.Context) error {
			_, err := service.Cleanup(taskCtx)
			return err
		})
	}
	go func() {
		run()
		ticker := time.NewTicker(cleanupInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				run()
			}
		}
	}()
}
