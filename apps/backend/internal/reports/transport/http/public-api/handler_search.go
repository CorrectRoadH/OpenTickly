package publicapi

import (
	"net/http"

	catalogapplication "opentoggl/backend/apps/backend/internal/catalog/application"
	publicreportsapi "opentoggl/backend/apps/backend/internal/http/generated/publicreports"
	"opentoggl/backend/apps/backend/internal/http/httperror"
	reportsapplication "opentoggl/backend/apps/backend/internal/reports/application"

	"github.com/labstack/echo/v5"
	"github.com/samber/lo"
)

// ---------------------------------------------------------------------------
// Search: Clients
// ---------------------------------------------------------------------------

func (handler *Handler) PostReportsApiV3WorkspaceWorkspaceIdSearchClients(
	ctx *echo.Context,
	workspaceID int,
) error {
	if _, err := handler.requireReportsScope(ctx, int64(workspaceID)); err != nil {
		return err
	}

	var request publicreportsapi.DtoClientFilterParamsRequest
	if err := ctx.Bind(&request); err != nil {
		return httperror.New(http.StatusBadRequest, "Bad Request").WithCause(err)
	}

	filter := catalogapplication.ListClientsFilter{}
	if request.Name != nil {
		filter.Name = *request.Name
	}

	clients, err := handler.catalog.ListClients(ctx.Request().Context(), int64(workspaceID), filter)
	if err != nil {
		return httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
	}

	result := make([]publicreportsapi.DtoClientFilterResponse, 0, len(clients))
	for _, c := range clients {
		if request.Ids != nil && len(*request.Ids) > 0 && !containsInt(*request.Ids, int(c.ID)) {
			continue
		}
		id := int(c.ID)
		result = append(result, publicreportsapi.DtoClientFilterResponse{
			Id:   &id,
			Name: lo.ToPtr(c.Name),
		})
	}
	return ctx.JSON(http.StatusOK, result)
}

// ---------------------------------------------------------------------------
// Search: Projects
// ---------------------------------------------------------------------------

func (handler *Handler) PostReportsApiV3WorkspaceWorkspaceIdSearchProjects(
	ctx *echo.Context,
	workspaceID int,
) error {
	if _, err := handler.requireReportsScope(ctx, int64(workspaceID)); err != nil {
		return err
	}

	var request publicreportsapi.DtoProjectFilterParamRequest
	if err := ctx.Bind(&request); err != nil {
		return httperror.New(http.StatusBadRequest, "Bad Request").WithCause(err)
	}

	filter := catalogapplication.ListProjectsFilter{Active: request.IsActive}
	if request.Name != nil {
		filter.Name = *request.Name
	}

	projects, err := handler.catalog.ListProjects(ctx.Request().Context(), int64(workspaceID), filter)
	if err != nil {
		return httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
	}

	result := make([]publicreportsapi.DtoProjectFilterResponse, 0, len(projects))
	for _, p := range projects {
		if request.Ids != nil && len(*request.Ids) > 0 && !containsInt(*request.Ids, int(p.ID)) {
			continue
		}
		id := int(p.ID)
		entry := publicreportsapi.DtoProjectFilterResponse{
			Active:   lo.ToPtr(p.Active),
			Billable: lo.ToPtr(p.Billable),
			Color:    lo.ToPtr(p.Color),
			Id:       &id,
			Name:     lo.ToPtr(p.Name),
		}
		if p.ClientID != nil {
			entry.ClientId = lo.ToPtr(int(*p.ClientID))
		}
		if p.Currency != nil {
			entry.Currency = p.Currency
		}
		result = append(result, entry)
	}
	return ctx.JSON(http.StatusOK, result)
}

// ---------------------------------------------------------------------------
// Search: Users
// ---------------------------------------------------------------------------

func (handler *Handler) PostReportsApiV3WorkspaceWorkspaceIdSearchUsers(
	ctx *echo.Context,
	workspaceID int,
) error {
	user, err := handler.requireReportsScope(ctx, int64(workspaceID))
	if err != nil {
		return err
	}

	var request publicreportsapi.DtoUserFilterParamsRequest
	if err := ctx.Bind(&request); err != nil {
		return httperror.New(http.StatusBadRequest, "Bad Request").WithCause(err)
	}

	directory, err := handler.membership.ListWorkspaceMemberDirectory(
		ctx.Request().Context(), int64(workspaceID), user.ID,
	)
	if err != nil {
		return reportError(err)
	}

	result := make([]publicreportsapi.DtoUserFilterResponse, 0, len(directory))
	for _, m := range directory {
		if request.Ids != nil && len(*request.Ids) > 0 && !containsInt(*request.Ids, int(m.UserID)) {
			continue
		}
		id := int(m.UserID)
		result = append(result, publicreportsapi.DtoUserFilterResponse{
			Id:   &id,
			Name: lo.ToPtr(m.FullName),
		})
	}
	return ctx.JSON(http.StatusOK, result)
}

// ---------------------------------------------------------------------------
// Search: Time Entries PDF (stub — no PDF library)
// ---------------------------------------------------------------------------

func (handler *Handler) PostReportsApiV3WorkspaceWorkspaceIdSearchTimeEntriesPdf(
	ctx *echo.Context,
	workspaceID int,
) error {
	return httperror.New(http.StatusNotImplemented, "PDF export is not yet supported")
}

// ---------------------------------------------------------------------------
// Search: Time Entries Totals
// ---------------------------------------------------------------------------

func (handler *Handler) PostReportsApiV3WorkspaceWorkspaceIdSearchTimeEntriesTotals(
	ctx *echo.Context,
	workspaceID int,
) error {
	user, err := handler.requireReportsScope(ctx, int64(workspaceID))
	if err != nil {
		return err
	}

	var request publicreportsapi.TotalsReportPost
	filters, err := bindWithNullableIDs(ctx, &request)
	if err != nil {
		return err
	}

	location := loadLocation(user.Timezone)
	startDate, endDate, err := resolveDateBounds(request.StartDate, request.EndDate, location)
	if err != nil {
		return err
	}

	query := reportsapplication.Query{
		WorkspaceID: int64(workspaceID),
		RequestedBy: user.ID,
		Timezone:    user.Timezone,
		StartDate:   startDate,
		EndDate:     endDate,
		ProjectIDs:  filters.ProjectIDs,
		NoProject:   filters.NoProject,
		TagIDs:      filters.TagIDs,
		NoTag:       filters.NoTag,
		TaskIDs:     filters.TaskIDs,
		NoTask:      filters.NoTask,
	}
	if err := handler.prepareReportQuery(ctx, &query, request.Rounding, request.RoundingMinutes); err != nil {
		return err
	}
	if request.Description != nil {
		query.Description = *request.Description
	}

	entries, err := handler.reports.BuildWeeklyReportEntries(ctx.Request().Context(), query)
	if err != nil {
		return httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
	}

	amounts, _, err := handler.reports.EntryBillableAmounts(ctx.Request().Context(), int64(workspaceID), entries)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, http.StatusText(http.StatusInternalServerError)).Wrap(err)
	}
	totalSeconds := 0
	billableAmountCents := 0

	// Build per-date graph if granularity is specified.
	granularity := lo.FromPtrOr(request.Granularity, "day")
	dateTotals := map[string]publicreportsapi.TotalsGraph{}
	for _, e := range entries {
		if request.Billable != nil && e.Billable != *request.Billable {
			continue
		}
		dateStr := bucketDate(e.Start, location, granularity)
		g := dateTotals[dateStr]
		secs := lo.FromPtrOr(g.Seconds, 0) + e.Duration
		g.Seconds = &secs
		totalSeconds += e.Duration
		if amount := amounts[e.ID]; amount != 0 {
			billableAmountCents += amount
			ba := lo.FromPtrOr(g.BillableAmountInCents, 0) + amount
			g.BillableAmountInCents = &ba
		}
		dateTotals[dateStr] = g
	}
	graph := make([]publicreportsapi.TotalsGraph, 0, len(dateTotals))
	for _, g := range dateTotals {
		graph = append(graph, g)
	}

	return ctx.JSON(http.StatusOK, publicreportsapi.TotalsReportData{
		Seconds:               &totalSeconds,
		BillableAmountInCents: lo.ToPtr(billableAmountCents),
		Graph:                 &graph,
	})
}
