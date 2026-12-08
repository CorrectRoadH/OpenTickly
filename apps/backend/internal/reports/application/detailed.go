package application

import (
	"context"

	trackingapplication "opentoggl/backend/apps/backend/internal/tracking/application"
)

// DetailedReportEntry is one row of the Detailed report: a workspace time
// entry with its report-rounded duration and the display name of its author.
type DetailedReportEntry struct {
	trackingapplication.TimeEntryView
	UserName string
}

// BuildDetailedReportEntries returns every matching workspace entry the
// Summary report totals, labelled with the member who tracked it.
func (service *Service) BuildDetailedReportEntries(ctx context.Context, query Query) ([]DetailedReportEntry, error) {
	entries, err := service.BuildWeeklyReportEntries(ctx, query)
	if err != nil {
		return nil, err
	}
	directory, err := service.membership.ListWorkspaceMemberDirectory(ctx, query.WorkspaceID, query.RequestedBy)
	if err != nil {
		return nil, err
	}
	userNames := buildUserNameIndex(directory)

	rows := make([]DetailedReportEntry, 0, len(entries))
	for _, entry := range entries {
		rows = append(rows, DetailedReportEntry{
			TimeEntryView: entry,
			UserName:      fallbackUserName(userNames[entry.UserID], entry.UserID),
		})
	}
	return rows, nil
}
