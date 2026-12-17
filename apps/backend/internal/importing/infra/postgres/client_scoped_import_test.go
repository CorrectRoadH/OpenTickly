package postgres

import (
	"log/slog"
	"testing"

	app "opentoggl/backend/apps/backend/internal/importing/application"
	"opentoggl/backend/apps/backend/internal/log"
	"opentoggl/backend/apps/backend/internal/testsupport/pgtest"
)

// Two clients each have a project called "General" in Toggl, both with a
// "Meeting" task. The import must keep them apart instead of filing both
// clients' entries under one project.
const sameProjectNameTwoClientsCSV = `"User","Email","Client","Project","Task","Description","Billable","Start date","Start time","End date","End time","Duration","Tags"
"Self","self@example.com","Client A","General","Meeting","a 1","No","2026-11-02","09:00:00","2026-11-02","10:00:00","01:00:00",""
"Self","self@example.com","Client B","General","Meeting","b 1","No","2026-11-02","10:00:00","2026-11-02","11:00:00","01:00:00",""
"Self","self@example.com","Client B","General","","b 2","No","2026-11-03","10:00:00","2026-11-03","11:00:00","01:00:00",""
"Self","self@example.com","","General","","no client","No","2026-11-04","10:00:00","2026-11-04","11:00:00","01:00:00",""
`

func clientScopedImportFixture(t *testing.T) (*Store, *app.Service) {
	t.Helper()
	db := pgtest.OpenEphemeral(t)
	_, err := db.Pool.Exec(t.Context(), `
		insert into tenant_organizations(name) values ('Org');
		insert into tenant_workspaces(organization_id,name) values (1,'Target');
		insert into identity_users(email,full_name,password_hash,api_token,state,product_emails_disable_code,weekly_report_disable_code)
		values ('self@example.com','Self','hash','token','active','product','weekly');
		insert into membership_workspace_members(workspace_id,user_id,email,role,state)
		values (1,1,'self@example.com','admin','joined');
	`)
	if err != nil {
		t.Fatal(err)
	}
	store := NewStore(db.Pool)
	service, err := app.NewService(store, log.NewZapLogger(slog.Default()))
	if err != nil {
		t.Fatal(err)
	}
	return store, service
}

func importCSV(t *testing.T, service *app.Service, content string) {
	t.Helper()
	job, err := service.StartWorkspaceTimeEntriesImport(t.Context(), 1, 1, app.ImportSourceTimeEntriesCSV, []byte(content))
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != app.ImportStatusCompleted {
		t.Fatalf("import job status = %q, error = %q", job.Status, job.ErrorMessage)
	}
}

func catalogNames(t *testing.T, store *Store) (projects string, tasks string) {
	t.Helper()
	err := store.pool.QueryRow(t.Context(), `
		select
			(select string_agg(p.name || ' / ' || coalesce(c.name, '-'), ', ' order by c.name nulls last)
				from catalog_projects p left join catalog_clients c on c.id = p.client_id),
			(select coalesce(string_agg(k.name || ' / ' || coalesce(c.name, '-'), ', ' order by c.name nulls last), '')
				from catalog_tasks k join catalog_projects p on p.id = k.project_id
				left join catalog_clients c on c.id = p.client_id)
	`).Scan(&projects, &tasks)
	if err != nil {
		t.Fatal(err)
	}
	return projects, tasks
}

func TestCSVImportKeepsSameNamedProjectsOfDifferentClientsApart(t *testing.T) {
	store, service := clientScopedImportFixture(t)
	importCSV(t, service, sameProjectNameTwoClientsCSV)
	// Importing the same file again must reuse the projects and tasks.
	importCSV(t, service, sameProjectNameTwoClientsCSV)

	var projectMismatches, taskMismatches int
	err := store.pool.QueryRow(t.Context(), `
		select
			(select count(*) from tracking_time_entries e
				join catalog_projects p on p.id = e.project_id
				where p.client_id is distinct from e.client_id),
			(select count(*) from tracking_time_entries e
				join catalog_tasks k on k.id = e.task_id
				where k.project_id is distinct from e.project_id)
	`).Scan(&projectMismatches, &taskMismatches)
	if err != nil {
		t.Fatal(err)
	}
	if projectMismatches != 0 || taskMismatches != 0 {
		t.Fatalf("%d entries on another client's project, %d on another project's task", projectMismatches, taskMismatches)
	}
	projects, tasks := catalogNames(t, store)
	if want := "General / Client A, General / Client B, General / -"; projects != want {
		t.Fatalf("projects = %q, want %q", projects, want)
	}
	if want := "Meeting / Client A, Meeting / Client B"; tasks != want {
		t.Fatalf("tasks = %q, want %q", tasks, want)
	}
}

func TestArchiveImportKeepsSameNamedProjectsOfDifferentClientsApart(t *testing.T) {
	store := importIdentityFixture(t)
	ctx := t.Context()
	_, err := store.pool.Exec(ctx, `
		insert into catalog_clients(id,workspace_id,name) values (10,1,'Client A');
		insert into catalog_projects(id,workspace_id,client_id,name) values (100,1,10,'General');
	`)
	if err != nil {
		t.Fatal(err)
	}
	clientA, clientB := int64(77), int64(78)
	cmd := app.ImportWorkspaceArchiveCommand{RequestedBy: 1, WorkspaceID: 1}
	cmd.Archive.Clients.Items = []app.ImportedClient{{ID: clientA, Name: "Client A"}, {ID: clientB, Name: "Client B"}}
	cmd.Archive.Projects.Items = []app.ImportedProject{
		{ID: 88, Name: "General", Active: true, ClientID: &clientA},
		{ID: 89, Name: "General", Active: true, ClientID: &clientB},
	}
	for range 2 {
		if err := store.ImportWorkspaceArchive(ctx, cmd); err != nil {
			t.Fatal(err)
		}
	}
	projects, _ := catalogNames(t, store)
	if want := "General / Client A, General / Client B"; projects != want {
		t.Fatalf("projects = %q, want %q", projects, want)
	}
}
