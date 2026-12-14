package publicapi

import (
	"net/http"
	tenantdomain "opentoggl/backend/apps/backend/internal/tenant/domain"
	"slices"
	"time"

	publicreportsapi "opentoggl/backend/apps/backend/internal/http/generated/publicreports"
	"opentoggl/backend/apps/backend/internal/http/httperror"
	reportsapplication "opentoggl/backend/apps/backend/internal/reports/application"

	"github.com/labstack/echo/v5"
	"github.com/samber/lo"
)

// ---------------------------------------------------------------------------
// Data Trends: Projects
// ---------------------------------------------------------------------------

func (handler *Handler) PostReportsApiV3WorkspaceWorkspaceIdDataTrendsProjects(
	ctx *echo.Context,
	workspaceID int,
) error {
	user, err := handler.requireReportsScope(ctx, int64(workspaceID))
	if err != nil {
		return err
	}

	var request publicreportsapi.BaseDataTrendsPost
	if err := ctx.Bind(&request); err != nil {
		return httperror.New(http.StatusBadRequest, "Bad Request").WithCause(err)
	}

	location := loadLocation(user.Timezone)
	startDate, endDate, err := resolveDateBounds(request.StartDate, request.EndDate, location)
	if err != nil {
		return err
	}

	entries, err := handler.reports.BuildWeeklyReportEntries(ctx.Request().Context(), reportsapplication.Query{
		WorkspaceID: int64(workspaceID),
		RequestedBy: user.ID,
		Timezone:    user.Timezone,
		StartDate:   startDate,
		EndDate:     endDate,
	})
	if err != nil {
		return httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
	}

	resolution := lo.FromPtrOr(request.Resolution, "day")
	idSet := intSetFromRequest(request.Ids)

	// Aggregate by date + project.
	type key struct {
		date      string
		projectID int64
	}
	buckets := map[key]*publicreportsapi.ProjectsDataTrendsProject{}
	dates := map[string]struct{}{}

	amounts, currency, err := handler.reports.EntryBillableAmounts(ctx.Request().Context(), int64(workspaceID), entries)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, http.StatusText(http.StatusInternalServerError)).Wrap(err)
	}

	for _, e := range entries {
		pid := derefInt64Ptr(e.ProjectID)
		if len(idSet) > 0 && !idSet[pid] {
			continue
		}
		if request.Billable != nil && e.Billable != *request.Billable {
			continue
		}
		if e.Duration <= 0 {
			continue
		}

		dateStr := bucketDate(e.Start, location, resolution)
		dates[dateStr] = struct{}{}
		k := key{date: dateStr, projectID: pid}
		p, ok := buckets[k]
		if !ok {
			id := int(pid)
			p = &publicreportsapi.ProjectsDataTrendsProject{
				ProjectId: &id,
				Name:      e.ProjectName,
				Color:     e.ProjectColor,
			}
			buckets[k] = p
		}
		total := lo.FromPtrOr(p.TotalSeconds, 0) + e.Duration
		p.TotalSeconds = &total
		if e.Billable {
			bs := lo.FromPtrOr(p.BillableSeconds, 0) + e.Duration
			p.BillableSeconds = &bs
			if amount := amounts[e.ID]; amount != 0 {
				earn := lo.FromPtrOr(p.Earnings, 0) + amount
				p.Earnings = &earn
			}
		}
	}

	sortedDates := sortedKeys(dates)
	graphData := make([]publicreportsapi.ProjectsDataTrendsGraphData, 0, len(sortedDates))
	for _, d := range sortedDates {
		var projects []publicreportsapi.ProjectsDataTrendsProject
		for k, v := range buckets {
			if k.date == d {
				projects = append(projects, *v)
			}
		}
		graphData = append(graphData, publicreportsapi.ProjectsDataTrendsGraphData{
			Date:     lo.ToPtr(d),
			Projects: &projects,
		})
	}

	return ctx.JSON(http.StatusOK, publicreportsapi.ProjectsDataTrendsReport{
		Currency: &currency,
		Graph: &publicreportsapi.ProjectsDataTrendsGraph{
			Data:       &graphData,
			Resolution: &resolution,
		},
	})
}

// ---------------------------------------------------------------------------
// Data Trends: Clients
// ---------------------------------------------------------------------------

func (handler *Handler) PostReportsApiV3WorkspaceWorkspaceIdDataTrendsClients(
	ctx *echo.Context,
	workspaceID int,
) error {
	user, err := handler.requireReportsScope(ctx, int64(workspaceID))
	if err != nil {
		return err
	}

	var request publicreportsapi.BaseDataTrendsPost
	if err := ctx.Bind(&request); err != nil {
		return httperror.New(http.StatusBadRequest, "Bad Request").WithCause(err)
	}

	location := loadLocation(user.Timezone)
	startDate, endDate, err := resolveDateBounds(request.StartDate, request.EndDate, location)
	if err != nil {
		return err
	}

	entries, err := handler.reports.BuildWeeklyReportEntries(ctx.Request().Context(), reportsapplication.Query{
		WorkspaceID: int64(workspaceID),
		RequestedBy: user.ID,
		Timezone:    user.Timezone,
		StartDate:   startDate,
		EndDate:     endDate,
	})
	if err != nil {
		return httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
	}

	resolution := lo.FromPtrOr(request.Resolution, "day")
	idSet := intSetFromRequest(request.Ids)

	type key struct {
		date     string
		clientID int64
	}
	buckets := map[key]*publicreportsapi.ClientsReportClient{}
	dates := map[string]struct{}{}

	amounts, currency, err := handler.reports.EntryBillableAmounts(ctx.Request().Context(), int64(workspaceID), entries)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, http.StatusText(http.StatusInternalServerError)).Wrap(err)
	}

	for _, e := range entries {
		cid := derefInt64Ptr(e.ClientID)
		if len(idSet) > 0 && !idSet[cid] {
			continue
		}
		if request.Billable != nil && e.Billable != *request.Billable {
			continue
		}
		if e.Duration <= 0 {
			continue
		}

		dateStr := bucketDate(e.Start, location, resolution)
		dates[dateStr] = struct{}{}
		k := key{date: dateStr, clientID: cid}
		c, ok := buckets[k]
		if !ok {
			id := int(cid)
			name := lo.FromPtrOr(e.ClientName, "(No client)")
			c = &publicreportsapi.ClientsReportClient{
				ClientId: &id,
				Name:     &name,
			}
			buckets[k] = c
		}
		total := lo.FromPtrOr(c.TotalSeconds, 0) + e.Duration
		c.TotalSeconds = &total
		if e.Billable {
			bs := lo.FromPtrOr(c.BillableSeconds, 0) + e.Duration
			c.BillableSeconds = &bs
			if amount := amounts[e.ID]; amount != 0 {
				earn := lo.FromPtrOr(c.Earnings, 0) + amount
				c.Earnings = &earn
			}
		}
	}

	// Build graph.
	sortedDates := sortedKeys(dates)
	data := make([]publicreportsapi.ClientsDataTrendsGraphData, 0, len(sortedDates))
	for _, d := range sortedDates {
		var clients []publicreportsapi.ClientsReportClient
		for k, v := range buckets {
			if k.date == d {
				clients = append(clients, *v)
			}
		}
		data = append(data, publicreportsapi.ClientsDataTrendsGraphData{
			Date:    lo.ToPtr(d),
			Clients: &clients,
		})
	}

	return ctx.JSON(http.StatusOK, publicreportsapi.ClientsDataTrendsReport{
		Currency: &currency,
		Graph: &publicreportsapi.ClientsDataTrendsGraph{
			Data:       &data,
			Resolution: &resolution,
		},
	})
}

// ---------------------------------------------------------------------------
// Data Trends: Users
// ---------------------------------------------------------------------------

func (handler *Handler) PostReportsApiV3WorkspaceWorkspaceIdDataTrendsUsers(
	ctx *echo.Context,
	workspaceID int,
) error {
	user, err := handler.requireReportsScope(ctx, int64(workspaceID))
	if err != nil {
		return err
	}

	var request publicreportsapi.BaseDataTrendsPost
	if err := ctx.Bind(&request); err != nil {
		return httperror.New(http.StatusBadRequest, "Bad Request").WithCause(err)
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
	}
	workspace, err := handler.tenant.GetWorkspace(ctx.Request().Context(), tenantdomain.WorkspaceID(query.WorkspaceID))
	if err != nil {
		return err
	}
	if err := handler.applyReportAccess(ctx, &query, workspace.Settings); err != nil {
		return err
	}
	entries, err := handler.reports.BuildWeeklyReportEntries(ctx.Request().Context(), query)
	if err != nil {
		return httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
	}

	directory, err := handler.membership.ListWorkspaceMemberDirectory(
		ctx.Request().Context(), int64(workspaceID), user.ID,
	)
	if err != nil {
		return reportError(err)
	}
	userNames := make(map[int64]string, len(directory))
	for _, m := range directory {
		userNames[m.UserID] = m.FullName
	}

	resolution := lo.FromPtrOr(request.Resolution, "day")
	idSet := intSetFromRequest(request.Ids)

	type key struct {
		date   string
		userID int64
	}
	buckets := map[key]*publicreportsapi.UsersDataTrendsUser{}
	dates := map[string]struct{}{}

	amounts, currency, err := handler.reports.EntryBillableAmounts(ctx.Request().Context(), int64(workspaceID), entries)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, http.StatusText(http.StatusInternalServerError)).Wrap(err)
	}

	for _, e := range entries {
		if len(idSet) > 0 && !idSet[e.UserID] {
			continue
		}
		if request.Billable != nil && e.Billable != *request.Billable {
			continue
		}
		if e.Duration <= 0 {
			continue
		}

		dateStr := bucketDate(e.Start, location, resolution)
		dates[dateStr] = struct{}{}
		k := key{date: dateStr, userID: e.UserID}
		u, ok := buckets[k]
		if !ok {
			id := int(e.UserID)
			name := userNames[e.UserID]
			if name == "" {
				name = "User"
			}
			u = &publicreportsapi.UsersDataTrendsUser{
				UserId: &id,
				Name:   &name,
			}
			buckets[k] = u
		}
		total := lo.FromPtrOr(u.TotalSeconds, 0) + e.Duration
		u.TotalSeconds = &total
		if e.Billable {
			bs := lo.FromPtrOr(u.BillableSeconds, 0) + e.Duration
			u.BillableSeconds = &bs
			if amount := amounts[e.ID]; amount != 0 {
				earn := lo.FromPtrOr(u.Earnings, 0) + amount
				u.Earnings = &earn
			}
		}
	}

	sortedDates := sortedKeys(dates)
	data := make([]publicreportsapi.UsersDataTrendsGraphData, 0, len(sortedDates))
	for _, d := range sortedDates {
		var users []publicreportsapi.UsersDataTrendsUser
		for k, v := range buckets {
			if k.date == d {
				users = append(users, *v)
			}
		}
		data = append(data, publicreportsapi.UsersDataTrendsGraphData{
			Date:  lo.ToPtr(d),
			Users: &users,
		})
	}

	return ctx.JSON(http.StatusOK, publicreportsapi.UsersDataTrendsReport{
		Currency: &currency,
		Graph: &publicreportsapi.UsersDataTrendsGraph{
			Data:       &data,
			Resolution: &resolution,
		},
	})
}

// ---------------------------------------------------------------------------
// Comparative
// ---------------------------------------------------------------------------

func (handler *Handler) PostReportsApiV3WorkspaceWorkspaceIdComparative(
	ctx *echo.Context,
	workspaceID int,
) error {
	user, err := handler.requireReportsScope(ctx, int64(workspaceID))
	if err != nil {
		return err
	}

	var request publicreportsapi.ComparativeComparativePost
	if err := ctx.Bind(&request); err != nil {
		return httperror.New(http.StatusBadRequest, "Bad Request").WithCause(err)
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
	}
	if request.ProjectIds != nil {
		query.ProjectIDs = intsToInt64s(*request.ProjectIds)
	}
	if request.TagIds != nil {
		query.TagIDs = intsToInt64s(*request.TagIds)
	}
	if request.TaskIds != nil {
		query.TaskIDs = intsToInt64s(*request.TaskIds)
	}

	entries, err := handler.reports.BuildWeeklyReportEntries(ctx.Request().Context(), query)
	if err != nil {
		return httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
	}

	resolution := lo.FromPtrOr(request.Resolution, "day")

	// Aggregate total seconds by date bucket.
	dateTotals := map[string]int{}
	for _, e := range entries {
		if request.Billable != nil && e.Billable != *request.Billable {
			continue
		}
		if e.Duration <= 0 {
			continue
		}
		dateStr := bucketDate(e.Start, location, resolution)
		dateTotals[dateStr] += e.Duration
	}

	sortedDates := make([]string, 0, len(dateTotals))
	for d := range dateTotals {
		sortedDates = append(sortedDates, d)
	}
	slices.Sort(sortedDates)

	data := make([]publicreportsapi.ComparativeGraphData, 0, len(sortedDates))
	for _, d := range sortedDates {
		total := dateTotals[d]
		data = append(data, publicreportsapi.ComparativeGraphData{
			Date:         lo.ToPtr(d),
			TotalSeconds: &total,
		})
	}

	return ctx.JSON(http.StatusOK, publicreportsapi.ComparativeReport{
		Graph: &publicreportsapi.ComparativeReportGraph{
			Data:       &data,
			Resolution: &resolution,
		},
	})
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func loadLocation(timezone string) *time.Location {
	if timezone == "" {
		return time.UTC
	}
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return time.UTC
	}
	return loc
}

func parseDate(s string, loc *time.Location) (time.Time, error) {
	t, err := time.ParseInLocation(time.DateOnly, s, loc)
	if err != nil {
		return time.Time{}, httperror.New(http.StatusBadRequest, "Wrong format date").WithCause(err)
	}
	return t, nil
}

// resolveDateBounds implements the official Toggl Reports v3 date-range
// semantics: "At least one parameter must be set". Only one of start_date /
// end_date is required; the missing bound is mirrored to the provided one,
// producing a single-day window. This matches the live api.track.toggl.com
// behavior observed across summary/weekly/detailed/data_trends/projects
// endpoints. When both are present, end must not precede start.
func resolveDateBounds(startStr *string, endStr *string, loc *time.Location) (time.Time, time.Time, error) {
	if startStr == nil && endStr == nil {
		return time.Time{}, time.Time{}, httperror.New(http.StatusBadRequest, "At least one parameter must be set")
	}
	if startStr == nil {
		startStr = endStr
	}
	if endStr == nil {
		endStr = startStr
	}
	start, err := time.ParseInLocation(time.DateOnly, *startStr, loc)
	if err != nil {
		return time.Time{}, time.Time{}, httperror.New(http.StatusBadRequest, "Wrong format date").WithCause(err)
	}
	end, err := time.ParseInLocation(time.DateOnly, *endStr, loc)
	if err != nil {
		return time.Time{}, time.Time{}, httperror.New(http.StatusBadRequest, "Wrong format date").WithCause(err)
	}
	if end.Before(start) {
		return time.Time{}, time.Time{}, httperror.New(http.StatusBadRequest, "end date must not be before start date")
	}
	return start, end, nil
}

func intSetFromRequest(ids *[]int) map[int64]bool {
	if ids == nil || len(*ids) == 0 {
		return nil
	}
	set := make(map[int64]bool, len(*ids))
	for _, id := range *ids {
		set[int64(id)] = true
	}
	return set
}

func derefInt64Ptr(v *int64) int64 {
	if v == nil {
		return 0
	}
	return *v
}

func bucketDate(t time.Time, loc *time.Location, resolution string) string {
	local := t.In(loc)
	switch resolution {
	case "week":
		year, week := local.ISOWeek()
		return time.Date(year, 1, 1, 0, 0, 0, 0, loc).
			AddDate(0, 0, (week-1)*7).Format(time.DateOnly)
	case "month":
		return time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, loc).Format(time.DateOnly)
	default: // "day"
		return local.Format(time.DateOnly)
	}
}

func sortedKeys(m map[string]struct{}) []string {
	result := make([]string, 0, len(m))
	for k := range m {
		result = append(result, k)
	}
	slices.Sort(result)
	return result
}
