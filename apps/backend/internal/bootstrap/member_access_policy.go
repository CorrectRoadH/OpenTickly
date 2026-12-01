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
			parts := strings.Split(strings.Trim(ctx.Request().URL.Path, "/"), "/")
			method := ctx.Request().Method
			if len(parts) >= 5 && parts[0] == "api" && parts[1] == "v9" && parts[2] == "audit_logs" {
				organizationID, err := strconv.ParseInt(parts[3], 10, 64)
				if err != nil {
					return httperror.New(http.StatusBadRequest, "invalid organization_id")
				}
				if err := handlers.requireOrganizationAdmin(ctx, organizationID); err != nil {
					return err
				}
			}
			if len(parts) >= 4 && parts[0] == "api" && parts[1] == "v9" && parts[2] == "organizations" {
				organizationID, err := strconv.ParseInt(parts[3], 10, 64)
				if err != nil {
					return httperror.New(http.StatusBadRequest, "invalid organization_id")
				}
				if err := handlers.requireOrganizationAdmin(ctx, organizationID); err != nil {
					return err
				}
			}
			if len(parts) >= 4 && parts[0] == "api" && parts[1] == "v9" && parts[2] == "workspaces" {
				workspaceID, err := strconv.ParseInt(parts[3], 10, 64)
				if err != nil {
					return httperror.New(http.StatusBadRequest, "invalid workspace_id")
				}
				if err := handlers.authorizeWorkspaceMemberRequest(ctx, workspaceID, method, parts[4:]); err != nil {
					return err
				}
			}
			if len(parts) >= 5 && parts[0] == "web" && parts[1] == "v1" && parts[2] == "workspaces" {
				workspaceID, err := strconv.ParseInt(parts[3], 10, 64)
				if err != nil {
					return httperror.New(http.StatusBadRequest, "invalid workspace_id")
				}
				switch parts[4] {
				case "members", "permissions", "settings", "sso-config":
					if err := handlers.requireWorkspaceAdmin(ctx, workspaceID); err != nil {
						return err
					}
				}
			}
			if len(parts) >= 4 && parts[0] == "web" && parts[1] == "v1" && parts[2] == "organizations" {
				organizationID, err := strconv.ParseInt(parts[3], 10, 64)
				if err != nil {
					return httperror.New(http.StatusBadRequest, "invalid organization_id")
				}
				if err := handlers.requireOrganizationAdmin(ctx, organizationID); err != nil {
					return err
				}
			}
			if len(parts) >= 5 && parts[0] == "webhooks" && parts[1] == "api" && parts[2] == "v1" && parts[3] == "subscriptions" {
				workspaceID, err := strconv.ParseInt(parts[4], 10, 64)
				if err != nil {
					return httperror.New(http.StatusBadRequest, "invalid workspace_id")
				}
				if err := handlers.requireWorkspaceAdmin(ctx, workspaceID); err != nil {
					return err
				}
			}
			if len(parts) >= 5 && parts[0] == "reports" && parts[1] == "api" && parts[2] == "v3" && parts[3] == "workspace" {
				workspaceID, err := strconv.ParseInt(parts[4], 10, 64)
				if err != nil {
					return httperror.New(http.StatusBadRequest, "invalid workspace_id")
				}
				ownReport := len(parts) >= 7 && (parts[5] == "weekly" || parts[5] == "summary") && strings.HasPrefix(parts[6], "time_entries")
				if !ownReport {
					if err := handlers.requireWorkspaceAdmin(ctx, workspaceID); err != nil {
						return err
					}
				}
			}
			if len(parts) >= 5 && parts[0] == "insights" && parts[1] == "api" && parts[2] == "v1" && parts[3] == "workspace" {
				workspaceID, err := strconv.ParseInt(parts[4], 10, 64)
				if err != nil {
					return httperror.New(http.StatusBadRequest, "invalid workspace_id")
				}
				if err := handlers.requireWorkspaceAdmin(ctx, workspaceID); err != nil {
					return err
				}
			}
			return next(ctx)
		}
	}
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
	if len(path) == 0 {
		if method != http.MethodGet {
			return handlers.requireWorkspaceAdmin(ctx, workspaceID)
		}
		return nil
	}
	resource := path[0]
	switch resource {
	case "time_entries", "favorites":
		return nil
	case "tasks":
		if method == http.MethodGet || (method == http.MethodPost && len(path) == 2 && path[1] == "data") {
			return nil
		}
		return handlers.requireWorkspaceAdmin(ctx, workspaceID)
	case "currencies", "logo":
		if method == http.MethodGet {
			return nil
		}
		return handlers.requireWorkspaceAdmin(ctx, workspaceID)
	case "project_users", "project_groups", "groups", "goals", "invoices", "rates", "reports", "exports", "subscription", "users", "workspace_users", "alerts":
		return handlers.requireWorkspaceAdmin(ctx, workspaceID)
	case "clients":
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
	case "dashboard":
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
			for _, rawID := range strings.Split(path[1], ",") {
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
