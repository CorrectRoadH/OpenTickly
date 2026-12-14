package postgres

import (
	"errors"
	"testing"

	app "opentoggl/backend/apps/backend/internal/importing/application"
	"opentoggl/backend/apps/backend/internal/testsupport/pgtest"
)

func importIdentityFixture(t *testing.T) *Store {
	t.Helper()
	db := pgtest.OpenEphemeral(t)
	_, err := db.Pool.Exec(t.Context(), `
		insert into tenant_organizations(name) values ('Org');
		insert into tenant_workspaces(organization_id,name) values (1,'Target'),(1,'Other');
		insert into identity_users(email,full_name,password_hash,api_token,state,product_emails_disable_code,weekly_report_disable_code)
		select email,'Original','hash',email,'active','product','weekly'
		from (values ('self@example.com'),('member@example.com'),('outside@example.com')) as users(email);
		insert into membership_workspace_members(workspace_id,user_id,email,role,state)
		values (1,2,'member@example.com','admin','joined'),(2,3,'outside@example.com','member','joined');
	`)
	if err != nil {
		t.Fatal(err)
	}
	return NewStore(db.Pool)
}

func TestImportArchiveResolvesLocalIdentities(t *testing.T) {
	store := importIdentityFixture(t)
	ctx := t.Context()
	cmd := app.ImportWorkspaceArchiveCommand{RequestedBy: 1, WorkspaceID: 1}
	cmd.Archive.WorkspaceUsers.Items = []app.ImportedWorkspaceUser{
		{UID: 3, ID: 1, Email: " New@Example.com ", Active: true},
		{UID: 900, Email: " SELF@example.com ", Name: "Changed", Active: true},
		{UID: 901, Email: " MEMBER@example.com ", Timezone: "Asia/Shanghai", Active: true},
		{UID: 902, Email: "another@example.com", Active: true},
	}
	cmd.Archive.Clients.Items = []app.ImportedClient{{ID: 77, Name: "Client", CreatorID: 3}}
	cmd.Archive.Projects.Items = []app.ImportedProject{{ID: 88, Name: "Project", Active: true}}
	cmd.Archive.ProjectUsers.Items = []app.ImportedProjectUser{{ProjectID: 88, UserID: 3}}
	if err := store.ImportWorkspaceArchive(ctx, cmd); err != nil {
		t.Fatal(err)
	}
	var unchanged, linked, local bool
	err := store.pool.QueryRow(ctx, `
		select (
			select count(*) = 3 from identity_users
			where id <= 3 and email = api_token and full_name = 'Original'
				and timezone = 'UTC' and default_workspace_id = 0
		),
		exists(select from membership_workspace_members where id=1 and user_id=2 and role='admin')
		and exists(select from membership_workspace_members where workspace_id=1 and user_id=1)
		and exists (
			select from identity_users u
			join catalog_project_users p on p.user_id = u.id
			join catalog_clients c on c.created_by = u.id
			join membership_workspace_members m on m.user_id = u.id
			where u.email = 'new@example.com' and p.project_id = 88 and c.id = 77
				and m.workspace_id = 1 and m.role = 'member'
		),
		exists(select from identity_users where email='another@example.com' and id<>902
		and api_token not like 'imported-token-%' and password_hash not like 'imported-user-%'
		and product_emails_disable_code not like 'imported-product-%' and weekly_report_disable_code not like 'imported-weekly-%')
	`).Scan(&unchanged, &linked, &local)
	if err != nil {
		t.Fatal(err)
	}
	if !unchanged || !linked || !local {
		t.Fatalf("unchanged identities=%t correct associations=%t local credentials and ID=%t", unchanged, linked, local)
	}
}

func TestImportArchiveRejectsOutsideIdentityAndRollsBack(t *testing.T) {
	store := importIdentityFixture(t)
	ctx := t.Context()
	cmd := app.ImportWorkspaceArchiveCommand{RequestedBy: 1, WorkspaceID: 1}
	cmd.Archive.WorkspaceUsers.Items = []app.ImportedWorkspaceUser{
		{UID: 777, Email: "first@example.com", Active: true},
		{UID: 778, Email: " OUTSIDE@example.com ", Active: true},
	}
	if err := store.ImportWorkspaceArchive(ctx, cmd); !errors.Is(err, app.ErrImportArchiveInvalid) {
		t.Errorf("expected rejected archive, got %v", err)
	}
	var users, members int
	if err := store.pool.QueryRow(ctx, `select (select count(*) from identity_users),(select count(*) from membership_workspace_members where workspace_id=1)`).Scan(&users, &members); err != nil {
		t.Fatal(err)
	}
	if users != 3 || members != 1 {
		t.Fatalf("after rollback got %d users and %d members", users, members)
	}
}

func TestImportArchiveRejectsAmbiguousNormalizedEmail(t *testing.T) {
	store := importIdentityFixture(t)
	ctx := t.Context()
	if _, err := store.pool.Exec(ctx, "update identity_users set email='SELF@example.com' where id=3"); err != nil {
		t.Fatal(err)
	}
	cmd := app.ImportWorkspaceArchiveCommand{RequestedBy: 1, WorkspaceID: 1}
	cmd.Archive.WorkspaceUsers.Items = []app.ImportedWorkspaceUser{{UID: 77, Email: "self@example.com", Active: true}}
	if err := store.ImportWorkspaceArchive(ctx, cmd); !errors.Is(err, app.ErrImportArchiveInvalid) {
		t.Fatalf("expected ambiguous email rejection, got %v", err)
	}
}
