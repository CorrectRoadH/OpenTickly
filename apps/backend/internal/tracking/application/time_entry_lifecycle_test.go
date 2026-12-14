package application_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	catalogapplication "opentoggl/backend/apps/backend/internal/catalog/application"
	identitydomain "opentoggl/backend/apps/backend/internal/identity/domain"
	identitypostgres "opentoggl/backend/apps/backend/internal/identity/infra/postgres"
	tenantdomain "opentoggl/backend/apps/backend/internal/tenant/domain"
	tenantpostgres "opentoggl/backend/apps/backend/internal/tenant/infra/postgres"
	"opentoggl/backend/apps/backend/internal/testsupport/pgtest"
	trackingapplication "opentoggl/backend/apps/backend/internal/tracking/application"

	"github.com/samber/lo"
)

// TestCreateStoppedTimeEntryPersistsFact verifies VAL-ENTRY-001:
// Creating a stopped time entry with explicit time information saves one canonical
// entry whose readback preserves the submitted description, workspace ownership,
// selected project/task/tag associations, and self-consistent time fields.
func TestCreateStoppedTimeEntryPersistsFact(t *testing.T) {
	database := pgtest.Open(t)
	ctx := context.Background()

	workspaceID, userID := seedTrackingWorkspaceWithUniqueEmail(t, ctx, database, "entry-lifecycle")
	catalogService := mustNewTrackingCatalogService(t, database)
	trackingService := mustNewTrackingService(t, database, catalogService, testLogger)

	// Create a project for associations
	project, err := catalogService.CreateProject(ctx, catalogapplication.CreateProjectCommand{
		IsPrivate:   lo.ToPtr(false),
		WorkspaceID: workspaceID,
		CreatedBy:   userID,
		Name:        "Entry Lifecycle Project",
	})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}

	// Create a task associated with the project
	task, err := catalogService.CreateTask(ctx, catalogapplication.CreateTaskCommand{
		WorkspaceID: workspaceID,
		CreatedBy:   userID,
		ProjectID:   &project.ID,
		Name:        "Entry Lifecycle Task",
	})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}

	// Create tags
	tag1, err := catalogService.CreateTag(ctx, catalogapplication.CreateTagCommand{
		WorkspaceID: workspaceID,
		CreatedBy:   userID,
		Name:        "Documentation",
	})
	if err != nil {
		t.Fatalf("create tag1: %v", err)
	}
	tag2, err := catalogService.CreateTag(ctx, catalogapplication.CreateTagCommand{
		WorkspaceID: workspaceID,
		CreatedBy:   userID,
		Name:        "Research",
	})
	if err != nil {
		t.Fatalf("create tag2: %v", err)
	}
	tagIDs := []int64{tag1.ID, tag2.ID}

	start := time.Date(2026, 3, 23, 10, 0, 0, 0, time.UTC)
	stop := time.Date(2026, 3, 23, 11, 30, 0, 0, time.UTC)
	description := "Writing documentation for tracking module"

	created, err := trackingService.CreateTimeEntry(ctx, trackingapplication.CreateTimeEntryCommand{
		WorkspaceID: workspaceID,
		UserID:      userID,
		Description: description,
		Start:       start,
		Stop:        &stop,
		ProjectID:   &project.ID,
		TaskID:      &task.ID,
		TagIDs:      tagIDs,
		Billable:    true,
		CreatedWith: "entry-lifecycle-test",
	})
	if err != nil {
		t.Fatalf("create stopped time entry: %v", err)
	}

	// Verify ID is assigned
	if created.ID == 0 {
		t.Fatalf("expected non-zero entry ID after creation")
	}

	// Verify time fields are preserved
	if !created.Start.Equal(start) {
		t.Fatalf("expected start %s, got %s", start, created.Start)
	}
	if created.Stop == nil || !created.Stop.Equal(stop) {
		t.Fatalf("expected stop %s, got %#v", stop, created.Stop)
	}

	// Verify duration is self-consistent
	expectedDuration := int(stop.Sub(start).Seconds())
	if created.Duration != expectedDuration {
		t.Fatalf("expected duration %d seconds, got %d", expectedDuration, created.Duration)
	}

	// Verify description is preserved
	if created.Description != description {
		t.Fatalf("expected description %q, got %q", description, created.Description)
	}

	// Verify project association
	if created.ProjectID == nil || *created.ProjectID != project.ID {
		t.Fatalf("expected project ID %d, got %#v", project.ID, created.ProjectID)
	}

	// Verify task association
	if created.TaskID == nil || *created.TaskID != task.ID {
		t.Fatalf("expected task ID %d, got %#v", task.ID, created.TaskID)
	}

	// Verify tag associations
	if len(created.TagIDs) != len(tagIDs) {
		t.Fatalf("expected %d tag IDs, got %d", len(tagIDs), len(created.TagIDs))
	}
	for _, expectedTagID := range tagIDs {
		if !lo.Contains(created.TagIDs, expectedTagID) {
			t.Fatalf("expected tag IDs %v to contain %d, got %v", tagIDs, expectedTagID, created.TagIDs)
		}
	}

	// Verify workspace and user ownership
	if created.WorkspaceID != workspaceID {
		t.Fatalf("expected workspace ID %d, got %d", workspaceID, created.WorkspaceID)
	}
	if created.UserID != userID {
		t.Fatalf("expected user ID %d, got %d", userID, created.UserID)
	}

	// Direct readback by ID must match all associations
	readback, err := trackingService.GetTimeEntry(ctx, workspaceID, userID, created.ID)
	if err != nil {
		t.Fatalf("get time entry by ID: %v", err)
	}
	if readback.ID != created.ID {
		t.Fatalf("expected readback ID %d, got %d", created.ID, readback.ID)
	}
	if readback.Description != description {
		t.Fatalf("expected readback description %q, got %q", description, readback.Description)
	}
	if readback.Duration != expectedDuration {
		t.Fatalf("expected readback duration %d, got %d", expectedDuration, readback.Duration)
	}
	if readback.ProjectID == nil || *readback.ProjectID != project.ID {
		t.Fatalf("expected readback project ID %d, got %#v", project.ID, readback.ProjectID)
	}
	if readback.TaskID == nil || *readback.TaskID != task.ID {
		t.Fatalf("expected readback task ID %d, got %#v", task.ID, readback.TaskID)
	}
	if len(readback.TagIDs) != len(tagIDs) {
		t.Fatalf("expected readback %d tag IDs, got %d", len(tagIDs), len(readback.TagIDs))
	}
	for _, expectedTagID := range tagIDs {
		if !lo.Contains(readback.TagIDs, expectedTagID) {
			t.Fatalf("expected readback tag IDs %v to contain %d, got %v", tagIDs, expectedTagID, readback.TagIDs)
		}
	}
}

// TestUpdateStoppedTimeEntryUpdatesCanonicalFact verifies VAL-ENTRY-002:
// Editing an existing stopped time entry and saving it changes the canonical
// stored fact. Reopening or directly re-reading the entry returns the updated values.
func TestUpdateStoppedTimeEntryUpdatesCanonicalFact(t *testing.T) {
	database := pgtest.Open(t)
	ctx := context.Background()

	workspaceID, userID := seedTrackingWorkspaceWithUniqueEmail(t, ctx, database, "update-entry")
	catalogService := mustNewTrackingCatalogService(t, database)
	trackingService := mustNewTrackingService(t, database, catalogService, testLogger)

	start := time.Date(2026, 3, 23, 10, 0, 0, 0, time.UTC)
	stop := time.Date(2026, 3, 23, 10, 30, 0, 0, time.UTC)
	entry, err := trackingService.CreateTimeEntry(ctx, trackingapplication.CreateTimeEntryCommand{
		WorkspaceID: workspaceID,
		UserID:      userID,
		Description: "Original description",
		Start:       start,
		Stop:        &stop,
		CreatedWith: "update-entry-test",
	})
	if err != nil {
		t.Fatalf("create time entry: %v", err)
	}

	// Update the time range
	newStart := time.Date(2026, 3, 23, 9, 45, 0, 0, time.UTC)
	newStop := time.Date(2026, 3, 23, 11, 0, 0, 0, time.UTC)
	newDescription := "Updated description with more detail"

	updated, err := trackingService.UpdateTimeEntry(ctx, trackingapplication.UpdateTimeEntryCommand{
		WorkspaceID:   workspaceID,
		TimeEntryID:   entry.ID,
		UserID:        userID,
		Description:   &newDescription,
		Start:         &newStart,
		Stop:          &newStop,
	})
	if err != nil {
		t.Fatalf("update time entry: %v", err)
	}

	// Verify updated fields
	if !updated.Start.Equal(newStart) {
		t.Fatalf("expected updated start %s, got %s", newStart, updated.Start)
	}
	if updated.Stop == nil || !updated.Stop.Equal(newStop) {
		t.Fatalf("expected updated stop %s, got %#v", newStop, updated.Stop)
	}
	if updated.Description != newDescription {
		t.Fatalf("expected updated description %q, got %q", newDescription, updated.Description)
	}

	// Verify duration is self-consistent after update
	expectedDuration := int(newStop.Sub(newStart).Seconds())
	if updated.Duration != expectedDuration {
		t.Fatalf("expected updated duration %d, got %d", expectedDuration, updated.Duration)
	}

	// Direct readback after update must return updated values
	readback, err := trackingService.GetTimeEntry(ctx, workspaceID, userID, entry.ID)
	if err != nil {
		t.Fatalf("get time entry after update: %v", err)
	}
	if !readback.Start.Equal(newStart) {
		t.Fatalf("expected readback start %s, got %s", newStart, readback.Start)
	}
	if readback.Stop == nil || !readback.Stop.Equal(newStop) {
		t.Fatalf("expected readback stop %s, got %#v", newStop, readback.Stop)
	}
	if readback.Duration != expectedDuration {
		t.Fatalf("expected readback duration %d, got %d", expectedDuration, readback.Duration)
	}
}

// TestInvalidTimeRangeIsRejectedWithoutMutation verifies VAL-ENTRY-003:
// If a user submits an invalid start/stop/duration combination such as
// stop < start, the system rejects the save with a fixed failure result
// and preserves the prior valid state.
func TestInvalidTimeRangeIsRejectedWithoutMutation(t *testing.T) {
	database := pgtest.Open(t)
	ctx := context.Background()

	workspaceID, userID := seedTrackingWorkspaceWithUniqueEmail(t, ctx, database, "invalid-range")
	catalogService := mustNewTrackingCatalogService(t, database)
	trackingService := mustNewTrackingService(t, database, catalogService, testLogger)

	// Create a valid entry first
	start := time.Date(2026, 3, 23, 10, 0, 0, 0, time.UTC)
	stop := time.Date(2026, 3, 23, 10, 30, 0, 0, time.UTC)
	entry, err := trackingService.CreateTimeEntry(ctx, trackingapplication.CreateTimeEntryCommand{
		WorkspaceID: workspaceID,
		UserID:      userID,
		Description: "Valid entry",
		Start:       start,
		Stop:        &stop,
		CreatedWith: "invalid-range-test",
	})
	if err != nil {
		t.Fatalf("create valid time entry: %v", err)
	}
	originalDuration := entry.Duration

	// Attempt to update with stop before start - should fail
	invalidStop := time.Date(2026, 3, 23, 9, 0, 0, 0, time.UTC) // before start
	_, err = trackingService.UpdateTimeEntry(ctx, trackingapplication.UpdateTimeEntryCommand{
		WorkspaceID: workspaceID,
		TimeEntryID: entry.ID,
		UserID:      userID,
		Start:       &start,
		Stop:        &invalidStop,
	})
	if err == nil {
		t.Fatalf("expected error when stop is before start, got nil")
	}
	if err != trackingapplication.ErrInvalidTimeRange {
		t.Fatalf("expected ErrInvalidTimeRange, got %v", err)
	}

	// Verify prior state is preserved
	readback, err := trackingService.GetTimeEntry(ctx, workspaceID, userID, entry.ID)
	if err != nil {
		t.Fatalf("get time entry after failed update: %v", err)
	}
	if !readback.Start.Equal(start) {
		t.Fatalf("expected preserved start %s, got %s", start, readback.Start)
	}
	if readback.Stop == nil || !readback.Stop.Equal(stop) {
		t.Fatalf("expected preserved stop %s, got %#v", stop, readback.Stop)
	}
	if readback.Duration != originalDuration {
		t.Fatalf("expected preserved duration %d, got %d", originalDuration, readback.Duration)
	}
}

// TestStartDurationMismatchIsRejectedWithoutMutation verifies VAL-ENTRY-003:
// If a user provides both explicit stop and duration but they are inconsistent
// (start + duration != stop), the system rejects the save with a fixed failure
// result and preserves the prior valid state without partial mutation.
func TestStartDurationMismatchIsRejectedWithoutMutation(t *testing.T) {
	database := pgtest.Open(t)
	ctx := context.Background()

	workspaceID, userID := seedTrackingWorkspaceWithUniqueEmail(t, ctx, database, "duration-mismatch")
	catalogService := mustNewTrackingCatalogService(t, database)
	trackingService := mustNewTrackingService(t, database, catalogService, testLogger)

	// Create a valid entry first
	start := time.Date(2026, 3, 23, 10, 0, 0, 0, time.UTC)
	stop := time.Date(2026, 3, 23, 10, 30, 0, 0, time.UTC)
	entry, err := trackingService.CreateTimeEntry(ctx, trackingapplication.CreateTimeEntryCommand{
		WorkspaceID: workspaceID,
		UserID:      userID,
		Description: "Valid entry",
		Start:       start,
		Stop:        &stop,
		CreatedWith: "duration-mismatch-test",
	})
	if err != nil {
		t.Fatalf("create valid time entry: %v", err)
	}
	originalDuration := entry.Duration

	// Attempt to update with stop and duration that don't match - should fail
	// start (10:00) + duration (60 min = 3600 sec) = stop should be 10:60 -> 11:00
	// but we provide stop as 10:30, which is inconsistent
	mismatchedStop := time.Date(2026, 3, 23, 10, 30, 0, 0, time.UTC)
	wrongDuration := 3600 // 60 minutes, but stop only accounts for 30 minutes

	_, err = trackingService.UpdateTimeEntry(ctx, trackingapplication.UpdateTimeEntryCommand{
		WorkspaceID: workspaceID,
		TimeEntryID: entry.ID,
		UserID:      userID,
		Start:       &start,
		Stop:        &mismatchedStop,
		Duration:    &wrongDuration,
	})
	if err == nil {
		t.Fatalf("expected error when start + duration != stop, got nil")
	}
	if err != trackingapplication.ErrInvalidTimeRange {
		t.Fatalf("expected ErrInvalidTimeRange, got %v", err)
	}

	// Verify prior state is preserved - no partial mutation
	readback, err := trackingService.GetTimeEntry(ctx, workspaceID, userID, entry.ID)
	if err != nil {
		t.Fatalf("get time entry after failed update: %v", err)
	}
	if !readback.Start.Equal(start) {
		t.Fatalf("expected preserved start %s, got %s", start, readback.Start)
	}
	if readback.Stop == nil || !readback.Stop.Equal(stop) {
		t.Fatalf("expected preserved stop %s, got %#v", stop, readback.Stop)
	}
	if readback.Duration != originalDuration {
		t.Fatalf("expected preserved duration %d, got %d", originalDuration, readback.Duration)
	}

	// Also test create with mismatched stop + duration
	anotherStart := time.Date(2026, 3, 23, 14, 0, 0, 0, time.UTC)
	anotherStop := time.Date(2026, 3, 23, 14, 45, 0, 0, time.UTC)
	anotherWrongDuration := 7200 // 2 hours, but stop only accounts for 45 minutes

	_, err = trackingService.CreateTimeEntry(ctx, trackingapplication.CreateTimeEntryCommand{
		WorkspaceID: workspaceID,
		UserID:      userID,
		Description: "Should fail on create",
		Start:       anotherStart,
		Stop:        &anotherStop,
		Duration:    &anotherWrongDuration,
		CreatedWith: "duration-mismatch-test",
	})
	if err == nil {
		t.Fatalf("expected error when creating with start + duration != stop, got nil")
	}
	if err != trackingapplication.ErrInvalidTimeRange {
		t.Fatalf("expected ErrInvalidTimeRange on create, got %v", err)
	}
}

// TestGetCurrentTimeEntryReturnsNullWhenIdle verifies VAL-ENTRY-004:
// When no timer is running, GetCurrentTimeEntry succeeds with an empty view
// (ID == 0), and the timer UI treats that exact transport result as the
// idle state rather than as a 404 or generic failure condition.
func TestGetCurrentTimeEntryReturnsNullWhenIdle(t *testing.T) {
	database := pgtest.Open(t)
	ctx := context.Background()

	_, userID := seedTrackingWorkspaceWithUniqueEmail(t, ctx, database, "idle-current")
	catalogService := mustNewTrackingCatalogService(t, database)
	trackingService := mustNewTrackingService(t, database, catalogService, testLogger)

	// No running entry exists - should return empty view
	entry, err := trackingService.GetCurrentTimeEntry(ctx, userID)
	if err != nil {
		t.Fatalf("expected no error when no running entry, got %v", err)
	}
	if entry.ID != 0 {
		t.Fatalf("expected empty entry with ID 0 when idle, got ID %d", entry.ID)
	}
}

// TestStartPlusDurationCreatesStoppedEntry verifies VAL-ENTRY-005:
// Creating a time entry with start plus a non-negative duration and no
// explicit stop materializes a stopped entry instead of a running timer.
// The readback includes a computed stop that is consistent with start + duration.
func TestStartPlusDurationCreatesStoppedEntry(t *testing.T) {
	database := pgtest.Open(t)
	ctx := context.Background()

	workspaceID, userID := seedTrackingWorkspaceWithUniqueEmail(t, ctx, database, "duration-entry")
	catalogService := mustNewTrackingCatalogService(t, database)
	trackingService := mustNewTrackingService(t, database, catalogService, testLogger)

	start := time.Date(2026, 3, 23, 14, 0, 0, 0, time.UTC)
	duration := 3600 // 1 hour in seconds

	// Create entry with start + duration, no explicit stop
	entry, err := trackingService.CreateTimeEntry(ctx, trackingapplication.CreateTimeEntryCommand{
		WorkspaceID: workspaceID,
		UserID:      userID,
		Description: "Duration-based entry",
		Start:       start,
		Duration:    &duration,
		CreatedWith: "duration-entry-test",
	})
	if err != nil {
		t.Fatalf("create time entry with duration: %v", err)
	}

	// Must have a stop - it's a stopped entry, not running
	if entry.Stop == nil {
		t.Fatalf("expected computed stop for duration-based entry, got nil")
	}

	// Stop must equal start + duration
	expectedStop := start.Add(time.Duration(duration) * time.Second)
	if !entry.Stop.Equal(expectedStop) {
		t.Fatalf("expected computed stop %s, got %s", expectedStop, *entry.Stop)
	}

	// Duration must match
	if entry.Duration != duration {
		t.Fatalf("expected duration %d, got %d", duration, entry.Duration)
	}

	// Entry must NOT appear as current running timer
	current, err := trackingService.GetCurrentTimeEntry(ctx, userID)
	if err != nil {
		t.Fatalf("get current time entry: %v", err)
	}
	if current.ID == entry.ID {
		t.Fatalf("expected duration-based entry to NOT appear as current running timer, but it did")
	}

	// Direct readback by ID must show stopped entry
	readback, err := trackingService.GetTimeEntry(ctx, workspaceID, userID, entry.ID)
	if err != nil {
		t.Fatalf("get time entry by ID: %v", err)
	}
	if readback.Stop == nil {
		t.Fatalf("expected readback stop to be set, got nil")
	}
	if !readback.Stop.Equal(expectedStop) {
		t.Fatalf("expected readback stop %s, got %s", expectedStop, *readback.Stop)
	}
}

// TestNegativeDurationCreatesRunningEntry verifies VAL-ENTRY-006:
// Toggl convention: creating a time entry with start + negative duration
// (duration = -(start unix epoch)) creates a running entry. The stored
// duration must equal -(start unix epoch).
func TestNegativeDurationCreatesRunningEntry(t *testing.T) {
	database := pgtest.Open(t)
	ctx := context.Background()

	workspaceID, userID := seedTrackingWorkspaceWithUniqueEmail(t, ctx, database, "neg-duration")
	catalogService := mustNewTrackingCatalogService(t, database)
	trackingService := mustNewTrackingService(t, database, catalogService, testLogger)

	start := time.Date(2026, 3, 28, 6, 0, 0, 0, time.UTC)
	negDuration := int(-start.Unix())

	entry, err := trackingService.CreateTimeEntry(ctx, trackingapplication.CreateTimeEntryCommand{
		WorkspaceID: workspaceID,
		UserID:      userID,
		Description: "running via negative duration",
		Start:       start,
		Duration:    &negDuration,
		CreatedWith: "neg-duration-test",
	})
	if err != nil {
		t.Fatalf("create running entry with negative duration: %v", err)
	}

	// Must be running (no stop)
	if entry.Stop != nil {
		t.Fatalf("expected running entry (nil stop), got stop %s", *entry.Stop)
	}

	// Duration must be -(start unix epoch)
	expectedDuration := int(-start.Unix())
	if entry.Duration != expectedDuration {
		t.Fatalf("expected duration %d, got %d", expectedDuration, entry.Duration)
	}

	// Must appear as current running timer
	current, err := trackingService.GetCurrentTimeEntry(ctx, userID)
	if err != nil {
		t.Fatalf("get current: %v", err)
	}
	if current.ID != entry.ID {
		t.Fatalf("expected current entry ID %d, got %d", entry.ID, current.ID)
	}
}

// TestStopRunningEntryWithNegativeDuration verifies VAL-ENTRY-007:
// When stopping a running entry, sending stop + the original negative duration
// must not be rejected. The server computes the correct positive duration
// from stop - start.
func TestStopRunningEntryWithNegativeDuration(t *testing.T) {
	database := pgtest.Open(t)
	ctx := context.Background()

	workspaceID, userID := seedTrackingWorkspaceWithUniqueEmail(t, ctx, database, "stop-neg-dur")
	catalogService := mustNewTrackingCatalogService(t, database)
	trackingService := mustNewTrackingService(t, database, catalogService, testLogger)

	start := time.Date(2026, 3, 28, 6, 0, 0, 0, time.UTC)
	negDuration := int(-start.Unix())

	entry, err := trackingService.CreateTimeEntry(ctx, trackingapplication.CreateTimeEntryCommand{
		WorkspaceID: workspaceID,
		UserID:      userID,
		Description: "will be stopped",
		Start:       start,
		Duration:    &negDuration,
		CreatedWith: "stop-neg-dur-test",
	})
	if err != nil {
		t.Fatalf("create running entry: %v", err)
	}

	// Stop the entry by sending stop + the original negative duration
	// (this is what the toggl CLI does)
	stopTime := time.Date(2026, 3, 28, 7, 0, 0, 0, time.UTC)
	updated, err := trackingService.UpdateTimeEntry(ctx, trackingapplication.UpdateTimeEntryCommand{
		WorkspaceID: workspaceID,
		TimeEntryID: entry.ID,
		UserID:      userID,
		Stop:        &stopTime,
		Duration:    &negDuration,
	})
	if err != nil {
		t.Fatalf("stop running entry with negative duration: %v", err)
	}

	// Must now be stopped
	if updated.Stop == nil {
		t.Fatalf("expected stopped entry, got nil stop")
	}
	if !updated.Stop.Equal(stopTime) {
		t.Fatalf("expected stop %s, got %s", stopTime, *updated.Stop)
	}

	// Duration must be positive: stop - start = 3600
	expectedDuration := 3600
	if updated.Duration != expectedDuration {
		t.Fatalf("expected duration %d, got %d", expectedDuration, updated.Duration)
	}

	// Must no longer appear as current
	current, err := trackingService.GetCurrentTimeEntry(ctx, userID)
	if err != nil {
		t.Fatalf("get current: %v", err)
	}
	if current.ID != 0 {
		t.Fatalf("expected no current entry after stop, got ID %d", current.ID)
	}
}

// seedTrackingWorkspaceWithUniqueEmail creates a workspace and user with a unique email
// to avoid conflicts in parallel test execution.
func seedTrackingWorkspaceWithUniqueEmail(t *testing.T, ctx context.Context, database *pgtest.Database, prefix string) (int64, int64) {
	t.Helper()

	tenantStore := tenantpostgres.NewStore(database.Pool)
	_, workspace, err := tenantStore.CreateOrganization(
		ctx,
		"Tracking Org",
		"Tracking Workspace",
		tenantdomain.DefaultWorkspaceSettings(),
	)
	if err != nil {
		t.Fatalf("create tracking tenant state: %v", err)
	}

	// Use unique user ID, email, and API token based on timestamp to avoid conflicts
	userID := int64(time.Now().UnixNano() % 1000000000)
	uniqueEmail := fmt.Sprintf("%s-%d@example.com", prefix, userID)
	uniqueAPIToken := fmt.Sprintf("token-%s-%d", prefix, userID)

	user, err := identitydomain.RegisterUser(identitydomain.RegisterParams{
		ID:       userID,
		Email:    uniqueEmail,
		FullName: "Tracking User",
		Password: "secret1",
		APIToken: uniqueAPIToken,
	})
	if err != nil {
		t.Fatalf("register tracking user: %v", err)
	}
	if err := identitypostgres.NewUserRepository(database.Pool).Save(ctx, user); err != nil {
		t.Fatalf("save tracking user: %v", err)
	}

	return int64(workspace.ID()), userID
}
