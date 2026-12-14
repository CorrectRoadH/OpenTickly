package bootstrap

import (
	"net/http"
	"strconv"
	"strings"

	catalogapplication "opentoggl/backend/apps/backend/internal/catalog/application"
	"opentoggl/backend/apps/backend/internal/http/httperror"
	membershipdomain "opentoggl/backend/apps/backend/internal/membership/domain"
	tenantdomain "opentoggl/backend/apps/backend/internal/tenant/domain"

	"github.com/labstack/echo/v5"
)

// memberAccessPolicy is a transport boundary shared by cookie and API-token
// requests. The navigation is only a convenience; these checks authorize the
// underlying endpoints even when a member opens a page URL or calls an API.
func memberAccessPolicy(handlers *routeHandlers) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(ctx *echo.Context) error {
			if err := handlers.authorizeMemberRoute(ctx); err != nil {
				return err
			}
			return next(ctx)
		}
	}
}

func (handlers *routeHandlers) authorizeMemberRoute(ctx *echo.Context) error {
	route, method := ctx.Path(), ctx.Request().Method
	const organization = "/api/v9/organizations/:organization_id"
	switch {
	case strings.HasPrefix(route, organization), strings.HasPrefix(route, "/api/v9/audit_logs/"), strings.HasPrefix(route, "/web/v1/organizations/:organization_id"):
		id, ok := parseOptionalPathID(ctx, "organization_id")
		if !ok {
			return httperror.New(http.StatusBadRequest, "invalid organization_id")
		}
		if (method == http.MethodGet && route == organization) || (method == http.MethodDelete && route == organization+"/users/leave") {
			return nil
		}
		return handlers.requireOrganizationAdmin(ctx, id)
	}
	if !strings.Contains(route, ":workspace_id") {
		return nil
	}
	id, ok := parseOptionalPathID(ctx, "workspace_id")
	if !ok {
		return httperror.New(http.StatusBadRequest, "invalid workspace_id")
	}
	const track = "/api/v9/workspaces/:workspace_id"
	const web = "/web/v1/workspaces/:workspace_id/"
	const reports = "/reports/api/v3/workspace/:workspace_id/"
	switch {
	case strings.HasPrefix(route, track):
		path := strings.TrimPrefix(route, track)
		if path == "" && method == http.MethodGet {
			return nil
		}
		return handlers.authorizeWorkspaceMemberRequest(ctx, id, method, strings.Split(strings.TrimPrefix(path, "/"), "/"))
	case strings.HasPrefix(route, web):
		resource, _, _ := strings.Cut(strings.TrimPrefix(route, web), "/")
		switch resource {
		case "members", "permissions", "settings", "sso-config":
			return handlers.requireWorkspaceAdmin(ctx, id)
		}
	case strings.HasPrefix(route, "/webhooks/api/v1/"), strings.HasPrefix(route, "/insights/api/v1/"):
		return handlers.requireWorkspaceAdmin(ctx, id)
	case strings.HasPrefix(route, reports):
		switch strings.TrimPrefix(route, reports) {
		case "filters/users", "search/users", "data_trends/users",
			"search/time_entries", "search/time_entries/totals", "search/time_entries.pdf", "search/time_entries.:extension",
			"weekly/time_entries", "weekly/time_entries.csv", "weekly/time_entries.pdf",
			"summary/time_entries", "summary/time_entries.pdf", "summary/time_entries.:extension":
			return nil
		}
		return handlers.requireWorkspaceAdmin(ctx, id)
	}
	return nil
}

func (handlers *routeHandlers) requireWorkspaceAdmin(ctx *echo.Context, workspaceID int64) error {
	if err := handlers.RequirePublicTrackWorkspace(ctx, workspaceID); err != nil {
		return err
	}
	user, err := handlers.RequirePublicTrackUser(ctx)
	if err != nil {
		return err
	}
	member, found, err := handlers.membershipApp.FindWorkspaceMemberByUserID(ctx.Request().Context(), workspaceID, user.ID)
	if err != nil {
		return httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
	}
	if found && member.Role == membershipdomain.WorkspaceRoleAdmin &&
		(member.State == membershipdomain.WorkspaceMemberStateJoined || member.State == membershipdomain.WorkspaceMemberStateRestored) {
		return nil
	}
	return httperror.New(http.StatusForbidden, "Workspace admin access required")
}

func (handlers *routeHandlers) RequirePublicTrackWorkspaceAdmin(ctx *echo.Context, workspaceID int64) error {
	return handlers.requireWorkspaceAdmin(ctx, workspaceID)
}

func (handlers *routeHandlers) requireOrganizationAdmin(ctx *echo.Context, organizationID int64) error {
	if err := handlers.RequirePublicTrackOrganization(ctx, organizationID); err != nil {
		return err
	}
	user, err := handlers.RequirePublicTrackUser(ctx)
	if err != nil {
		return err
	}
	members, err := handlers.membershipApp.ListOrganizationMembers(ctx.Request().Context(), organizationID)
	if err != nil {
		return httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
	}
	for _, member := range members {
		if member.UserID == user.ID && member.State == membershipdomain.OrganizationMemberStateJoined &&
			(member.Role == membershipdomain.OrganizationRoleAdmin || member.Role == membershipdomain.OrganizationRoleOwner) {
			return nil
		}
	}
	return httperror.New(http.StatusForbidden, "Organization admin access required")
}

func (handlers *routeHandlers) authorizeWorkspaceMemberRequest(ctx *echo.Context, workspaceID int64, method string, path []string) error {
	resource := path[0]
	switch resource {
	case "time_entries", "favorites":
		return nil
	case "tasks":
		if method == http.MethodGet || (method == http.MethodPost && len(path) == 2 && path[1] == "data") {
			return nil
		}
		return handlers.requireWorkspaceAdmin(ctx, workspaceID)
	case "currencies", "logo", "preferences", "timesheets", "track_reminders", "project_users":
		if method == http.MethodGet && len(path) == 1 {
			return nil
		}
		return handlers.requireWorkspaceAdmin(ctx, workspaceID)
	case "clients":
		if method == http.MethodGet || (method == http.MethodPost && len(path) == 2 && path[1] == "data") {
			return nil
		}
		if method == http.MethodPost && len(path) == 1 {
			workspace, err := handlers.tenantApp.GetWorkspace(ctx.Request().Context(), tenantdomain.WorkspaceID(workspaceID))
			if err != nil {
				return httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
			}
			if !workspace.Settings.OnlyAdminsMayCreateProjects() {
				return nil
			}
		}
		return handlers.requireWorkspaceAdmin(ctx, workspaceID)
	case "users", "dashboard":
		if resource == "users" && (method != http.MethodGet || len(path) != 1) {
			return handlers.requireWorkspaceAdmin(ctx, workspaceID)
		}
		workspace, err := handlers.tenantApp.GetWorkspace(ctx.Request().Context(), tenantdomain.WorkspaceID(workspaceID))
		if err != nil {
			return httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
		}
		if workspace.Settings.OnlyAdminsSeeTeamDashboard() {
			return handlers.requireWorkspaceAdmin(ctx, workspaceID)
		}
		return nil
	case "tags":
		if method == http.MethodGet {
			return nil
		}
		workspace, err := handlers.tenantApp.GetWorkspace(ctx.Request().Context(), tenantdomain.WorkspaceID(workspaceID))
		if err != nil {
			return httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
		}
		if workspace.Settings.OnlyAdminsMayCreateTags() {
			return handlers.requireWorkspaceAdmin(ctx, workspaceID)
		}
		return nil
	case "projects":
		if method != http.MethodGet && !(method == http.MethodPost && len(path) == 1) {
			return handlers.requireWorkspaceAdmin(ctx, workspaceID)
		}
		if method == http.MethodGet && len(path) >= 2 {
			if path[1] == "templates" {
				return nil
			}
			if len(path) >= 3 && (path[2] == "statistics" || path[2] == "periods") {
				return handlers.requireWorkspaceAdmin(ctx, workspaceID)
			}
			for _, rawID := range strings.Split(ctx.Param("project_id"), ",") {
				projectID, err := strconv.ParseInt(rawID, 10, 64)
				if err != nil {
					return handlers.requireWorkspaceAdmin(ctx, workspaceID)
				}
				if err := handlers.requireVisibleProject(ctx, workspaceID, projectID); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return handlers.requireWorkspaceAdmin(ctx, workspaceID)
}

func (handlers *routeHandlers) requireVisibleProject(ctx *echo.Context, workspaceID, projectID int64) error {
	if err := handlers.RequirePublicTrackWorkspace(ctx, workspaceID); err != nil {
		return err
	}
	user, err := handlers.RequirePublicTrackUser(ctx)
	if err != nil {
		return err
	}
	isAdmin, err := handlers.catalogApp.IsWorkspaceAdmin(ctx.Request().Context(), workspaceID, user.ID)
	if err != nil {
		return httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
	}
	if isAdmin {
		return nil
	}
	projects, err := handlers.catalogApp.ListProjects(ctx.Request().Context(), workspaceID, catalogapplication.ListProjectsFilter{
		ProjectID: &projectID, VisibleToUserID: &user.ID, Page: 1, PerPage: 1,
	})
	if err != nil {
		return httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
	}
	if len(projects) == 0 {
		return httperror.New(http.StatusForbidden, "Project access required")
	}
	return nil
}
