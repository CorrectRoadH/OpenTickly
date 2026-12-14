package publicapi

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"

	publicreportsapi "opentoggl/backend/apps/backend/internal/http/generated/publicreports"
	"opentoggl/backend/apps/backend/internal/http/httperror"
	reportsapplication "opentoggl/backend/apps/backend/internal/reports/application"

	"github.com/labstack/echo/v5"
	"github.com/samber/lo"
)

// ---------------------------------------------------------------------------
// Search: Time Entries (Detailed Report)
// ---------------------------------------------------------------------------

func (handler *Handler) PostReportsApiV3WorkspaceWorkspaceIdSearchTimeEntries(
	ctx *echo.Context,
	workspaceID int,
) error {
	user, err := handler.requireReportsScope(ctx, int64(workspaceID))
	if err != nil {
		return err
	}

	var request publicreportsapi.DetailedPost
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

	entries, err := handler.reports.BuildDetailedReportEntries(ctx.Request().Context(), query)
	if err != nil {
		return reportError(err)
	}

	// Filter by billable.
	if request.Billable != nil {
		var filtered []reportsapplication.DetailedReportEntry
		for _, e := range entries {
			if e.Billable == *request.Billable {
				filtered = append(filtered, e)
			}
		}
		entries = filtered
	}

	// Build response rows. The upstream schema leaves the body untyped; rows
	// carry the display names the Detailed table and filters need.
	type detailedRow struct {
		ID           int      `json:"id"`
		UserID       int      `json:"user_id"`
		Username     string   `json:"username"`
		ProjectID    *int     `json:"project_id,omitempty"`
		ProjectName  *string  `json:"project_name,omitempty"`
		ProjectColor *string  `json:"project_color,omitempty"`
		ClientName   *string  `json:"client_name,omitempty"`
		TaskID       *int     `json:"task_id,omitempty"`
		TaskName     *string  `json:"task_name,omitempty"`
		Description  string   `json:"description"`
		Billable     bool     `json:"billable"`
		Start        string   `json:"start"`
		Stop         string   `json:"stop,omitempty"`
		Duration     int      `json:"dur"`
		TagIDs       []int    `json:"tag_ids,omitempty"`
		TagNames     []string `json:"tag_names,omitempty"`
	}

	rows := make([]detailedRow, 0, len(entries))
	for _, e := range entries {
		row := detailedRow{
			ID:           int(e.ID),
			UserID:       int(e.UserID),
			Username:     e.UserName,
			ProjectName:  e.ProjectName,
			ProjectColor: e.ProjectColor,
			ClientName:   e.ClientName,
			TaskName:     e.TaskName,
			TagNames:     e.TagNames,
			Description:  e.Description,
			Billable:     e.Billable,
			Start:        e.Start.Format("2006-01-02T15:04:05+00:00"),
			Duration:     e.Duration * 1000, // Toggl returns milliseconds.
		}
		if e.ProjectID != nil {
			row.ProjectID = lo.ToPtr(int(*e.ProjectID))
		}
		if e.TaskID != nil {
			row.TaskID = lo.ToPtr(int(*e.TaskID))
		}
		if e.Stop != nil {
			row.Stop = e.Stop.Format("2006-01-02T15:04:05+00:00")
		}
		if len(e.TagIDs) > 0 {
			row.TagIDs = make([]int, len(e.TagIDs))
			for i, tid := range e.TagIDs {
				row.TagIDs[i] = int(tid)
			}
		}
		rows = append(rows, row)
	}

	return ctx.JSON(http.StatusOK, rows)
}

// ---------------------------------------------------------------------------
// Search: Time Entries Export (csv)
// ---------------------------------------------------------------------------

func (handler *Handler) PostReportsApiV3WorkspaceWorkspaceIdSearchTimeEntriesExtension(
	ctx *echo.Context,
	workspaceID int,
	extension string,
) error {
	if extension != "csv" {
		return httperror.New(http.StatusBadRequest, "Only csv export is currently supported")
	}

	user, err := handler.requireReportsScope(ctx, int64(workspaceID))
	if err != nil {
		return err
	}

	var request publicreportsapi.DetailedSearchExportPost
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

	entries, err := handler.reports.BuildDetailedReportEntries(ctx.Request().Context(), query)
	if err != nil {
		return reportError(err)
	}

	ctx.Response().Header().Set("Content-Type", "text/csv")
	ctx.Response().Header().Set("Content-Disposition", "attachment; filename=time_entries.csv")
	ctx.Response().WriteHeader(http.StatusOK)

	w := csv.NewWriter(ctx.Response())
	_ = w.Write([]string{"User", "Description", "Project", "Start", "Stop", "Duration (s)", "Billable"})
	for _, e := range entries {
		stop := ""
		if e.Stop != nil {
			stop = e.Stop.Format("2006-01-02 15:04:05")
		}
		_ = w.Write([]string{
			e.UserName,
			e.Description,
			lo.FromPtrOr(e.ProjectName, ""),
			e.Start.Format("2006-01-02 15:04:05"),
			stop,
			strconv.Itoa(e.Duration),
			fmt.Sprintf("%t", e.Billable),
		})
	}
	w.Flush()
	return nil
}
