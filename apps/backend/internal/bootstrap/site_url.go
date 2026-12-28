package bootstrap

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// siteURLReaderFromDB reads the public site_url from instance_admin_config.
// It exposes only the site URL — no sensitive fields like SMTP credentials.
type siteURLReaderFromDB struct {
	pool interface {
		QueryRow(context.Context, string, ...any) pgx.Row
	}
}

func (r *siteURLReaderFromDB) ReadSiteURL(ctx context.Context) string {
	site, err := r.read(ctx)
	if ctx.Err() == nil && transientSiteRead(err) {
		// Retry only this read, never replay the caller's OAuth operation or reuse a stale issuer.
		retryCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		for _, delay := range []time.Duration{250 * time.Millisecond, time.Second} {
			select {
			case <-retryCtx.Done():
				return ""
			case <-time.After(delay):
			}
			site, err = r.read(retryCtx)
			if !transientSiteRead(err) {
				break
			}
		}
	}
	if err != nil {
		if ctx.Err() == nil && !errors.Is(err, pgx.ErrNoRows) {
			slog.WarnContext(ctx, "instance site URL read failed", "transient", transientSiteRead(err))
		}
		return ""
	}
	return site
}

func (r *siteURLReaderFromDB) read(ctx context.Context) (string, error) {
	var site string
	err := r.pool.QueryRow(ctx, `SELECT site_url FROM instance_admin_config WHERE id = 1`).Scan(&site)
	return site, err
}

func transientSiteRead(err error) bool {
	if err == nil {
		return false
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "57P01", "57P02", "57P03", "08003", "08006":
			return true
		}
		return false
	}
	return errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.ECONNRESET) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, syscall.EPIPE)
}
