package application_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"opentoggl/backend/apps/backend/internal/log"
	membershipapplication "opentoggl/backend/apps/backend/internal/membership/application"
	membershipdomain "opentoggl/backend/apps/backend/internal/membership/domain"
)

func newICalFeedService(t *testing.T, siteURL string) (*membershipapplication.Service, *inMemoryInviteStore, membershipapplication.WorkspaceMemberView) {
	t.Helper()
	member := makeManager()
	store := newInMemoryInviteStore(member)
	service, err := membershipapplication.NewService(
		store,
		membershipapplication.WithLogger(log.NopLogger()),
		membershipapplication.WithSiteURLReader(&fakeSiteURLReader{url: siteURL}),
	)
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	return service, store, member
}

func feedToken(t *testing.T, url string) string {
	t.Helper()
	_, token, found := strings.Cut(url, membershipapplication.WorkspaceICalFeedPathPrefix)
	if !found || token == "" {
		t.Fatalf("feed url %q has no token", url)
	}
	return token
}

func TestICalFeedIsOffUntilToggledOn(t *testing.T) {
	ctx := context.Background()
	service, _, member := newICalFeedService(t, "https://track.example.com/")

	feed, err := service.WorkspaceICalFeed(ctx, member.WorkspaceID, *member.UserID)
	if err != nil || feed.Enabled || feed.URL != "" {
		t.Fatalf("expected disabled feed without url, got %+v err=%v", feed, err)
	}

	feed, err = service.ToggleWorkspaceICalFeed(ctx, member.WorkspaceID, *member.UserID)
	if err != nil {
		t.Fatalf("toggle on: %v", err)
	}
	if !feed.Enabled || !strings.HasPrefix(feed.URL, "https://track.example.com/api/v9/ical/workspace_user/") {
		t.Fatalf("expected enabled feed with absolute url, got %+v", feed)
	}
	owner, err := service.ResolveWorkspaceICalFeedToken(ctx, feedToken(t, feed.URL))
	if err != nil || owner.WorkspaceID != member.WorkspaceID || owner.UserID != *member.UserID {
		t.Fatalf("expected token to resolve to member, got %+v err=%v", owner, err)
	}
}

func TestICalFeedPauseKeepsTokenAndBlocksResolution(t *testing.T) {
	ctx := context.Background()
	service, _, member := newICalFeedService(t, "")

	enabled, err := service.ToggleWorkspaceICalFeed(ctx, member.WorkspaceID, *member.UserID)
	if err != nil {
		t.Fatalf("toggle on: %v", err)
	}
	if !strings.HasPrefix(enabled.URL, membershipapplication.WorkspaceICalFeedPathPrefix) {
		t.Fatalf("expected root-relative url without site url, got %q", enabled.URL)
	}
	token := feedToken(t, enabled.URL)

	paused, err := service.ToggleWorkspaceICalFeed(ctx, member.WorkspaceID, *member.UserID)
	if err != nil || paused.Enabled || paused.URL != "" {
		t.Fatalf("expected paused feed, got %+v err=%v", paused, err)
	}
	if _, err := service.ResolveWorkspaceICalFeedToken(ctx, token); !errors.Is(err, membershipapplication.ErrWorkspaceICalFeedNotFound) {
		t.Fatalf("expected paused token to be rejected, got %v", err)
	}

	resumed, err := service.ToggleWorkspaceICalFeed(ctx, member.WorkspaceID, *member.UserID)
	if err != nil || resumed.URL != enabled.URL {
		t.Fatalf("expected resume to restore the same url %q, got %+v err=%v", enabled.URL, resumed, err)
	}
}

func TestICalFeedResetRotatesToken(t *testing.T) {
	ctx := context.Background()
	service, _, member := newICalFeedService(t, "https://track.example.com")

	enabled, err := service.ToggleWorkspaceICalFeed(ctx, member.WorkspaceID, *member.UserID)
	if err != nil {
		t.Fatalf("toggle on: %v", err)
	}
	reset, err := service.ResetWorkspaceICalFeed(ctx, member.WorkspaceID, *member.UserID)
	if err != nil || !reset.Enabled || reset.URL == enabled.URL {
		t.Fatalf("expected enabled feed with a new url, got %+v err=%v", reset, err)
	}
	if _, err := service.ResolveWorkspaceICalFeedToken(ctx, feedToken(t, enabled.URL)); !errors.Is(err, membershipapplication.ErrWorkspaceICalFeedNotFound) {
		t.Fatalf("expected old token to be rejected, got %v", err)
	}
	if _, err := service.ResolveWorkspaceICalFeedToken(ctx, feedToken(t, reset.URL)); err != nil {
		t.Fatalf("expected new token to resolve, got %v", err)
	}
}

func TestICalFeedRejectsInactiveMembersAndBadTokens(t *testing.T) {
	ctx := context.Background()
	service, store, member := newICalFeedService(t, "")

	enabled, err := service.ToggleWorkspaceICalFeed(ctx, member.WorkspaceID, *member.UserID)
	if err != nil {
		t.Fatalf("toggle on: %v", err)
	}
	token := feedToken(t, enabled.URL)

	for _, bad := range []string{"", "not-a-token", strings.ToUpper(token), token + "0"} {
		if _, err := service.ResolveWorkspaceICalFeedToken(ctx, bad); !errors.Is(err, membershipapplication.ErrWorkspaceICalFeedNotFound) {
			t.Fatalf("expected token %q to be rejected, got %v", bad, err)
		}
	}

	disabled := store.members[member.ID]
	disabled.State = membershipdomain.WorkspaceMemberStateDisabled
	store.members[member.ID] = disabled

	if _, err := service.ResolveWorkspaceICalFeedToken(ctx, token); !errors.Is(err, membershipapplication.ErrWorkspaceICalFeedNotFound) {
		t.Fatalf("expected disabled member's feed to be rejected, got %v", err)
	}
	if _, err := service.ToggleWorkspaceICalFeed(ctx, member.WorkspaceID, *member.UserID); !errors.Is(err, membershipapplication.ErrWorkspaceMemberRequired) {
		t.Fatalf("expected disabled member to be refused, got %v", err)
	}
}
