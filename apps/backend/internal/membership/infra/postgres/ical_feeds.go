package postgres

import (
	"context"
	"errors"
	"fmt"

	membershipapplication "opentoggl/backend/apps/backend/internal/membership/application"

	"github.com/jackc/pgx/v5"
)

func (store *Store) FindWorkspaceICalFeed(
	ctx context.Context,
	workspaceID, userID int64,
) (membershipapplication.WorkspaceICalFeedView, bool, error) {
	return store.findWorkspaceICalFeed(ctx, `
		select workspace_id, user_id, token, enabled
		from membership_workspace_ical_feeds
		where workspace_id = $1 and user_id = $2
	`, workspaceID, userID)
}

func (store *Store) FindWorkspaceICalFeedByToken(
	ctx context.Context,
	token string,
) (membershipapplication.WorkspaceICalFeedView, bool, error) {
	return store.findWorkspaceICalFeed(ctx, `
		select workspace_id, user_id, token, enabled
		from membership_workspace_ical_feeds
		where token = $1
	`, token)
}

func (store *Store) SaveWorkspaceICalFeed(ctx context.Context, view membershipapplication.WorkspaceICalFeedView) error {
	_, err := store.pool.Exec(ctx, `
		insert into membership_workspace_ical_feeds (workspace_id, user_id, token, enabled)
		values ($1, $2, $3, $4)
		on conflict (workspace_id, user_id) do update
		set token = excluded.token, enabled = excluded.enabled, updated_at = now()
	`, view.WorkspaceID, view.UserID, view.Token, view.Enabled)
	if err != nil {
		return fmt.Errorf("save workspace ical feed: %w", err)
	}
	return nil
}

func (store *Store) findWorkspaceICalFeed(
	ctx context.Context,
	query string,
	args ...any,
) (membershipapplication.WorkspaceICalFeedView, bool, error) {
	var view membershipapplication.WorkspaceICalFeedView
	err := store.pool.QueryRow(ctx, query, args...).Scan(&view.WorkspaceID, &view.UserID, &view.Token, &view.Enabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return membershipapplication.WorkspaceICalFeedView{}, false, nil
	}
	if err != nil {
		return membershipapplication.WorkspaceICalFeedView{}, false, fmt.Errorf("find workspace ical feed: %w", err)
	}
	return view, true, nil
}
