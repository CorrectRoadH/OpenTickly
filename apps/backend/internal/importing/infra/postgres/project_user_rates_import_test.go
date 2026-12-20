package postgres

import (
	"testing"

	catalogapplication "opentoggl/backend/apps/backend/internal/catalog/application"
	app "opentoggl/backend/apps/backend/internal/importing/application"

	"github.com/samber/lo"
)

func TestArchiveImportPreservesProjectUserRates(t *testing.T) {
	store := importIdentityFixture(t)
	ctx := t.Context()

	cmd := app.ImportWorkspaceArchiveCommand{RequestedBy: 1, WorkspaceID: 1}
	cmd.Archive.WorkspaceUsers.Items = []app.ImportedWorkspaceUser{
		{ID: 10, UID: 10, Email: "owner@example.com", Name: "Owner", Active: true, Admin: true},
	}
	cmd.Archive.Projects.Items = []app.ImportedProject{
		{ID: 20, Name: "Advisory", Active: true, Billable: true},
	}
	cmd.Archive.ProjectUsers.Items = []app.ImportedProjectUser{
		{
			ID:          30,
			WorkspaceID: 1,
			ProjectID:   20,
			UserID:      10,
			Manager:     true,
			Rate:        lo.ToPtr(125.5),
			LaborCost:   lo.ToPtr(55.0),
		},
	}

	// Importing twice must stay idempotent without creating duplicate active rows.
	for range 2 {
		if err := store.ImportWorkspaceArchive(ctx, cmd); err != nil {
			t.Fatal(err)
		}
	}

	var projectID, userID int64
	if err := store.pool.QueryRow(ctx, `
		select project_id, user_id from catalog_project_users limit 1
	`).Scan(&projectID, &userID); err != nil {
		t.Fatal(err)
	}

	levelID := catalogapplication.EncodeProjectUserID(projectID, userID)
	var billableCount, laborCount int
	var billableAmount, laborAmount float64
	if err := store.pool.QueryRow(ctx, `
		select
			count(*) filter (where type = 'billable_rates' and end_at is null),
			coalesce(max(amount) filter (where type = 'billable_rates' and end_at is null), 0),
			count(*) filter (where type = 'labor_costs' and end_at is null),
			coalesce(max(amount) filter (where type = 'labor_costs' and end_at is null), 0)
		from catalog_rates
		where workspace_id = 1 and level = 'project_user' and level_id = $1 and project_user_id = $1
	`, levelID).Scan(&billableCount, &billableAmount, &laborCount, &laborAmount); err != nil {
		t.Fatal(err)
	}
	if billableCount != 1 || billableAmount != 125.5 {
		t.Fatalf("billable rate = (%d rows, %v), want (1, 125.5)", billableCount, billableAmount)
	}
	if laborCount != 1 || laborAmount != 55.0 {
		t.Fatalf("labor cost = (%d rows, %v), want (1, 55.0)", laborCount, laborAmount)
	}
}
