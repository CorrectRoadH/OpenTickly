package application

import (
	"context"
	"errors"
	"strings"
)

// WorkspaceICalFeedPathPrefix is the Toggl v9 path that serves a workspace
// user's iCalendar feed (GET /api/v9/ical/workspace_user/{token}).
const WorkspaceICalFeedPathPrefix = "/api/v9/ical/workspace_user/"

// workspaceICalFeedTokenLength is the hex length of a feed token (32 bytes).
const workspaceICalFeedTokenLength = 64

var ErrWorkspaceICalFeedNotFound = errors.New("workspace ical feed not found")

// WorkspaceICalFeedView is the stored feed state of one workspace user. The
// token is a read-only bearer capability; the feed is opt-in (Enabled=false
// until the user turns it on).
type WorkspaceICalFeedView struct {
	WorkspaceID int64
	UserID      int64
	Token       string
	Enabled     bool
}

// WorkspaceICalFeed is the Toggl `ical_enabled` / `ical_url` pair. URL is empty
// while the feed is off.
type WorkspaceICalFeed struct {
	Enabled bool
	URL     string
}

// WorkspaceICalFeed returns the caller's feed state in a workspace. A user who
// never enabled the feed gets a disabled feed without a URL.
func (service *Service) WorkspaceICalFeed(ctx context.Context, workspaceID, userID int64) (WorkspaceICalFeed, error) {
	view, found, err := service.store.FindWorkspaceICalFeed(ctx, workspaceID, userID)
	if err != nil || !found {
		return WorkspaceICalFeed{}, err
	}
	return service.icalFeed(ctx, view), nil
}

// ToggleWorkspaceICalFeed switches the caller's feed on or off. The first
// switch-on mints the token; switching off keeps the token so the same link
// works again after a resume.
func (service *Service) ToggleWorkspaceICalFeed(ctx context.Context, workspaceID, userID int64) (WorkspaceICalFeed, error) {
	view, err := service.loadOrNewICalFeed(ctx, workspaceID, userID)
	if err != nil {
		return WorkspaceICalFeed{}, err
	}
	view.Enabled = !view.Enabled
	return service.saveICalFeed(ctx, view)
}

// ResetWorkspaceICalFeed rotates the caller's feed token so the old link stops
// working. The on/off state is kept.
func (service *Service) ResetWorkspaceICalFeed(ctx context.Context, workspaceID, userID int64) (WorkspaceICalFeed, error) {
	view, err := service.loadOrNewICalFeed(ctx, workspaceID, userID)
	if err != nil {
		return WorkspaceICalFeed{}, err
	}
	token, err := newWorkspaceInviteToken()
	if err != nil {
		return WorkspaceICalFeed{}, err
	}
	view.Token = token
	return service.saveICalFeed(ctx, view)
}

// ResolveWorkspaceICalFeedToken returns the owner of an enabled feed token.
// Unknown, disabled, and malformed tokens, and owners who are no longer
// active workspace members, all resolve to ErrWorkspaceICalFeedNotFound.
func (service *Service) ResolveWorkspaceICalFeedToken(ctx context.Context, token string) (WorkspaceICalFeedView, error) {
	if !isWorkspaceICalFeedToken(token) {
		return WorkspaceICalFeedView{}, ErrWorkspaceICalFeedNotFound
	}
	view, found, err := service.store.FindWorkspaceICalFeedByToken(ctx, token)
	if err != nil {
		return WorkspaceICalFeedView{}, err
	}
	if !found || !view.Enabled {
		return WorkspaceICalFeedView{}, ErrWorkspaceICalFeedNotFound
	}
	if err := service.requireActiveMember(ctx, view.WorkspaceID, view.UserID); err != nil {
		if errors.Is(err, ErrWorkspaceMemberRequired) {
			return WorkspaceICalFeedView{}, ErrWorkspaceICalFeedNotFound
		}
		return WorkspaceICalFeedView{}, err
	}
	return view, nil
}

func (service *Service) loadOrNewICalFeed(ctx context.Context, workspaceID, userID int64) (WorkspaceICalFeedView, error) {
	if err := service.requireActiveMember(ctx, workspaceID, userID); err != nil {
		return WorkspaceICalFeedView{}, err
	}
	view, found, err := service.store.FindWorkspaceICalFeed(ctx, workspaceID, userID)
	if err != nil || found {
		return view, err
	}
	token, err := newWorkspaceInviteToken()
	if err != nil {
		return WorkspaceICalFeedView{}, err
	}
	return WorkspaceICalFeedView{WorkspaceID: workspaceID, UserID: userID, Token: token}, nil
}

func (service *Service) saveICalFeed(ctx context.Context, view WorkspaceICalFeedView) (WorkspaceICalFeed, error) {
	if err := service.store.SaveWorkspaceICalFeed(ctx, view); err != nil {
		return WorkspaceICalFeed{}, err
	}
	return service.icalFeed(ctx, view), nil
}

// icalFeed builds the public feed URL from the configured site URL. Without a
// site URL the URL stays root-relative; the web client resolves it against
// its own origin.
func (service *Service) icalFeed(ctx context.Context, view WorkspaceICalFeedView) WorkspaceICalFeed {
	if !view.Enabled {
		return WorkspaceICalFeed{}
	}
	siteURL := ""
	if service.siteURLReader != nil {
		siteURL = strings.TrimRight(strings.TrimSpace(service.siteURLReader.ReadSiteURL(ctx)), "/")
	}
	return WorkspaceICalFeed{Enabled: true, URL: siteURL + WorkspaceICalFeedPathPrefix + view.Token}
}

func isWorkspaceICalFeedToken(token string) bool {
	if len(token) != workspaceICalFeedTokenLength {
		return false
	}
	for _, char := range token {
		if (char < '0' || char > '9') && (char < 'a' || char > 'f') {
			return false
		}
	}
	return true
}
