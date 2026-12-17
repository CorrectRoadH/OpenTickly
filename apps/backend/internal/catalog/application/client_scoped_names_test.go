package application_test

import (
	"context"
	"testing"

	catalogapplication "opentoggl/backend/apps/backend/internal/catalog/application"
	"opentoggl/backend/apps/backend/internal/testsupport/pgtest"
)

// Toggl allows a project name once per client and a task name once per project.
func TestProjectNamesAreUniquePerClientAndTaskNamesPerProject(t *testing.T) {
	database := pgtest.Open(t)
	ctx := context.Background()
	_, workspaceID, userID := seedCatalogOrgWorkspaceAndUser(t, ctx, database)
	service := mustNewCatalogService(t, database)

	createClient := func(name string) *int64 {
		t.Helper()
		client, err := service.CreateClient(ctx, catalogapplication.CreateClientCommand{
			WorkspaceID: workspaceID, CreatedBy: userID, Name: name,
		})
		if err != nil {
			t.Fatalf("create client %q: %v", name, err)
		}
		return &client.ID
	}
	createProject := func(clientID *int64, name string) (catalogapplication.ProjectView, error) {
		return service.CreateProject(ctx, catalogapplication.CreateProjectCommand{
			WorkspaceID: workspaceID, CreatedBy: userID, ClientID: clientID, Name: name,
		})
	}
	createTask := func(projectID int64, name string) error {
		_, err := service.CreateTask(ctx, catalogapplication.CreateTaskCommand{
			WorkspaceID: workspaceID, CreatedBy: userID, ProjectID: &projectID, Name: name,
		})
		return err
	}

	clientA, clientB := createClient("Client A"), createClient("Client B")
	generalA, err := createProject(clientA, "General")
	if err != nil {
		t.Fatalf("create General for client A: %v", err)
	}
	generalB, err := createProject(clientB, "General")
	if err != nil {
		t.Fatalf("create General for client B: %v", err)
	}
	if _, err := createProject(nil, "General"); err != nil {
		t.Fatalf("create General without client: %v", err)
	}
	if _, err := createProject(clientA, "general"); err == nil {
		t.Fatal("created a second General for client A")
	}
	if _, err := createProject(nil, "General"); err == nil {
		t.Fatal("created a second General without client")
	}

	if err := createTask(generalA.ID, "Meeting"); err != nil {
		t.Fatalf("create Meeting in client A's General: %v", err)
	}
	if err := createTask(generalB.ID, "Meeting"); err != nil {
		t.Fatalf("create Meeting in client B's General: %v", err)
	}
	if err := createTask(generalA.ID, "meeting"); err == nil {
		t.Fatal("created a second Meeting in client A's General")
	}
}
