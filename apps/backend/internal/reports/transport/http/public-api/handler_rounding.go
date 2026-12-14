package publicapi

import (
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/samber/lo"
	catalogapplication "opentoggl/backend/apps/backend/internal/catalog/application"
	"opentoggl/backend/apps/backend/internal/http/httperror"
	reportsapplication "opentoggl/backend/apps/backend/internal/reports/application"
	tenantdomain "opentoggl/backend/apps/backend/internal/tenant/domain"
)

func (handler *Handler) prepareReportQuery(ctx *echo.Context, query *reportsapplication.Query, mode, minutes *int) error {
	workspace, err := handler.tenant.GetWorkspace(ctx.Request().Context(), tenantdomain.WorkspaceID(query.WorkspaceID))
	if err != nil {
		return err
	}
	rounding, err := reportsapplication.NewDurationRounding(
		lo.FromPtrOr(mode, int(workspace.Settings.Rounding())),
		lo.FromPtrOr(minutes, workspace.Settings.RoundingMinutes()),
	)
	if err != nil {
		return httperror.New(http.StatusBadRequest, err.Error())
	}
	query.Rounding = rounding
	return handler.applyReportAccess(ctx, query, workspace.Settings)
}

func (handler *Handler) applyReportAccess(ctx *echo.Context, query *reportsapplication.Query, settings tenantdomain.WorkspaceSettings) error {
	request := ctx.Request().Context()
	admin, err := handler.catalog.IsWorkspaceAdmin(request, query.WorkspaceID, query.RequestedBy)
	if err != nil || admin {
		return err
	}
	query.OwnEntriesOnly = settings.PublicProjectAccess() == tenantdomain.WorkspacePublicProjectAccessAdmins
	query.VisibleProjects = make(map[int64]bool)
	const pageSize = 200
	for page := 1; ; page++ {
		projects, err := handler.catalog.ListProjects(request, query.WorkspaceID, catalogapplication.ListProjectsFilter{
			VisibleToUserID: &query.RequestedBy, Page: page, PerPage: pageSize,
		})
		if err != nil {
			return err
		}
		for _, project := range projects {
			query.VisibleProjects[project.ID] = true
		}
		if len(projects) < pageSize {
			return nil
		}
	}
}
