package publicapi

import (
	"context"
	"net/http"

	billingdomain "opentoggl/backend/apps/backend/internal/billing/domain"
	catalogapplication "opentoggl/backend/apps/backend/internal/catalog/application"
	publictrackapi "opentoggl/backend/apps/backend/internal/http/generated/publictrack"
	"opentoggl/backend/apps/backend/internal/http/httperror"
	membershipapplication "opentoggl/backend/apps/backend/internal/membership/application"
	membershipdomain "opentoggl/backend/apps/backend/internal/membership/domain"
	tenantapplication "opentoggl/backend/apps/backend/internal/tenant/application"
	tenantdomain "opentoggl/backend/apps/backend/internal/tenant/domain"

	"github.com/labstack/echo/v5"
	"github.com/samber/lo"
)

func (handler *Handler) GetPublicTrackOrganizations(ctx *echo.Context) error {
	user, err := handler.scope.RequirePublicTrackUser(ctx)
	if err != nil {
		return err
	}

	organizations, err := handler.tenant.ListOrganizationsByUserID(ctx.Request().Context(), user.ID)
	if err != nil {
		return mapError(err)
	}

	response := make([]publictrackapi.ModelsMeOrganization, 0, len(organizations))
	for _, view := range organizations {
		role, err := handler.membership.OrganizationRole(ctx.Request().Context(), int64(view.ID), user.ID)
		if err != nil {
			return mapError(err)
		}
		response = append(response, meOrganizationBody(view, role))
	}
	return ctx.JSON(http.StatusOK, response)
}

func (handler *Handler) workspaceRole(ctx context.Context, workspaceID, userID int64) (membershipdomain.WorkspaceRole, error) {
	member, found, err := handler.membership.FindWorkspaceMemberByUserID(ctx, workspaceID, userID)
	if err != nil || !found || (member.State != membershipdomain.WorkspaceMemberStateJoined && member.State != membershipdomain.WorkspaceMemberStateRestored) {
		return "", err
	}
	return member.Role, nil
}

func (handler *Handler) GetPublicTrackWorkspaces(ctx *echo.Context) error {
	workspaces, err := handler.PublicTrackWorkspaces(ctx)
	if err != nil {
		return err
	}
	return ctx.JSON(http.StatusOK, workspaces)
}

func (handler *Handler) PublicTrackWorkspaces(ctx *echo.Context) ([]publictrackapi.WorkspaceWithActiveProjectCount, error) {
	user, err := handler.scope.RequirePublicTrackUser(ctx)
	if err != nil {
		return nil, err
	}

	workspaces, err := handler.tenant.ListWorkspacesByUserID(ctx.Request().Context(), user.ID)
	if err != nil {
		return nil, mapError(err)
	}

	response := make([]publictrackapi.WorkspaceWithActiveProjectCount, 0, len(workspaces))
	for _, view := range workspaces {
		role, err := handler.workspaceRole(ctx.Request().Context(), int64(view.ID), user.ID)
		if err != nil {
			return nil, mapError(err)
		}
		icalFeed, err := handler.membership.WorkspaceICalFeed(ctx.Request().Context(), int64(view.ID), user.ID)
		if err != nil {
			return nil, mapError(err)
		}
		filter := catalogapplication.ListProjectsFilter{Active: lo.ToPtr(true), Page: 1, PerPage: 200}
		if role != membershipdomain.WorkspaceRoleAdmin {
			filter.VisibleToUserID = &user.ID
		}
		projects, projectErr := handler.catalog.ListProjects(ctx.Request().Context(), int64(view.ID), filter)
		if projectErr != nil {
			return nil, httperror.New(http.StatusInternalServerError, projectErr.Error()).WithCause(projectErr)
		}

		response = append(response, publictrackapi.WorkspaceWithActiveProjectCount{
			ActiveProjectCount: lo.ToPtr(len(projects)),
			Admin:              lo.ToPtr(role == membershipdomain.WorkspaceRoleAdmin),
			BusinessWs:         lo.ToPtr(view.Commercial.Subscription.Plan == billingdomain.PlanEnterprise),
			DefaultCurrency:    lo.ToPtr(view.Settings.DefaultCurrency()),
			DefaultHourlyRate:  float32Ptr(view.Settings.DefaultHourlyRate()),
			HideStartEndTimes:  lo.ToPtr(view.Settings.HideStartEndTimes()),
			IcalEnabled:        lo.ToPtr(icalFeed.Enabled),
			IcalUrl:            lo.ToPtr(icalFeed.URL),
			Id:                 intPointer(int64(view.ID)),
			LimitPublicProjectData: lo.ToPtr(
				view.Settings.PublicProjectAccess() == tenantdomain.WorkspacePublicProjectAccessAdmins,
			),
			LogoUrl:                     lo.ToPtr(brandingURL(view.Branding.LogoStorageKey)),
			Name:                        lo.ToPtr(view.Name),
			OnlyAdminsMayCreateProjects: lo.ToPtr(view.Settings.OnlyAdminsMayCreateProjects()),
			OnlyAdminsMayCreateTags:     lo.ToPtr(view.Settings.OnlyAdminsMayCreateTags()),
			OnlyAdminsSeeTeamDashboard:  lo.ToPtr(view.Settings.OnlyAdminsSeeTeamDashboard()),
			OrganizationId:              intPointer(int64(view.OrganizationID)),
			Premium:                     lo.ToPtr(view.Commercial.Subscription.Plan != billingdomain.PlanFree),
			ProjectsBillableByDefault:   lo.ToPtr(view.Settings.ProjectsBillableByDefault()),
			ProjectsEnforceBillable:     lo.ToPtr(view.Settings.ProjectsEnforceBillable()),
			ProjectsPrivateByDefault:    lo.ToPtr(view.Settings.ProjectsPrivateByDefault()),
			ReportsCollapse:             lo.ToPtr(view.Settings.ReportsCollapse()),
			Role:                        lo.ToPtr(string(role)),
			Rounding:                    lo.ToPtr(int(view.Settings.Rounding())),
			RoundingMinutes:             lo.ToPtr(view.Settings.RoundingMinutes()),
		})
	}

	return response, nil
}

func meOrganizationBody(view tenantapplication.OrganizationView, role membershipdomain.OrganizationRole) publictrackapi.ModelsMeOrganization {
	permissions := []string{}
	if organizationAdmin(role) {
		permissions = append(permissions, "admin")
	}
	return publictrackapi.ModelsMeOrganization{
		Admin:                   lo.ToPtr(organizationAdmin(role)),
		Id:                      intPointer(int64(view.ID)),
		IsMultiWorkspaceEnabled: lo.ToPtr(true),
		MaxWorkspaces:           intPointer(12),
		Name:                    lo.ToPtr(view.Name),
		Owner:                   lo.ToPtr(role == membershipdomain.OrganizationRoleOwner),
		Permissions:             &permissions,
		PricingPlanEnterprise:   lo.ToPtr(view.Commercial.Subscription.Plan == billingdomain.PlanEnterprise),
		PricingPlanName:         lo.ToPtr(titleCasePlan(view.Commercial.Subscription.Plan)),
		UserCount:               intPointer(int64(len(view.WorkspaceIDs))),
	}
}

func organizationBody(view tenantapplication.OrganizationView, role membershipdomain.OrganizationRole) organizationResponse {
	return organizationResponse{
		ID:                      int64(view.ID),
		Name:                    view.Name,
		Admin:                   organizationAdmin(role),
		MaxWorkspaces:           12,
		PricingPlanName:         titleCasePlan(view.Commercial.Subscription.Plan),
		IsMultiWorkspaceEnabled: true,
		UserCount:               len(view.WorkspaceIDs),
	}
}

func workspaceBody(
	view tenantapplication.WorkspaceView,
	role membershipdomain.WorkspaceRole,
	icalFeed membershipapplication.WorkspaceICalFeed,
) publictrackapi.GithubComTogglTogglApiInternalModelsWorkspace {
	return publictrackapi.GithubComTogglTogglApiInternalModelsWorkspace{
		Admin:                       lo.ToPtr(role == membershipdomain.WorkspaceRoleAdmin),
		BusinessWs:                  lo.ToPtr(view.Commercial.Subscription.Plan == billingdomain.PlanEnterprise),
		DefaultCurrency:             lo.ToPtr(view.Settings.DefaultCurrency()),
		DefaultHourlyRate:           float32Ptr(view.Settings.DefaultHourlyRate()),
		DisableTimesheetView:        lo.ToPtr(!view.Settings.ShowTimesheetView()),
		HideStartEndTimes:           lo.ToPtr(view.Settings.HideStartEndTimes()),
		IcalEnabled:                 lo.ToPtr(icalFeed.Enabled),
		IcalUrl:                     lo.ToPtr(icalFeed.URL),
		Id:                          intPointer(int64(view.ID)),
		LimitPublicProjectData:      lo.ToPtr(view.Settings.PublicProjectAccess() == tenantdomain.WorkspacePublicProjectAccessAdmins),
		LogoUrl:                     lo.ToPtr(brandingURL(view.Branding.LogoStorageKey)),
		Name:                        lo.ToPtr(view.Name),
		OnlyAdminsMayCreateProjects: lo.ToPtr(view.Settings.OnlyAdminsMayCreateProjects()),
		OnlyAdminsMayCreateTags:     lo.ToPtr(view.Settings.OnlyAdminsMayCreateTags()),
		OnlyAdminsSeeTeamDashboard:  lo.ToPtr(view.Settings.OnlyAdminsSeeTeamDashboard()),
		OrganizationId:              intPointer(int64(view.OrganizationID)),
		Premium:                     lo.ToPtr(view.Commercial.Subscription.Plan != billingdomain.PlanFree),
		ProjectsBillableByDefault:   lo.ToPtr(view.Settings.ProjectsBillableByDefault()),
		ProjectsEnforceBillable:     lo.ToPtr(view.Settings.ProjectsEnforceBillable()),
		ProjectsPrivateByDefault:    lo.ToPtr(view.Settings.ProjectsPrivateByDefault()),
		ReportsCollapse:             lo.ToPtr(view.Settings.ReportsCollapse()),
		Role:                        lo.ToPtr(string(role)),
		Rounding:                    lo.ToPtr(int(view.Settings.Rounding())),
		RoundingMinutes:             lo.ToPtr(view.Settings.RoundingMinutes()),
	}
}

func organizationAdmin(role membershipdomain.OrganizationRole) bool {
	return role == membershipdomain.OrganizationRoleOwner || role == membershipdomain.OrganizationRoleAdmin
}
