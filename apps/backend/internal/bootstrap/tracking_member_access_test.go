package bootstrap

import (
	"context"
	"net/http"
	"os"
	"testing"

	"github.com/samber/lo"
	trackapi "opentoggl/backend/apps/backend/internal/http/generated/publictrack"
	"opentoggl/backend/apps/backend/internal/testsupport/pgtest"
)

func TestTimeEntryProjectVisibility(t *testing.T) {
	db := pgtest.Open(t)
	redisURL := os.Getenv("REDIS_URL")
	if redisURL == "" {
		redisURL = "redis://127.0.0.1:6379/0"
	}
	app, err := NewApp(Config{
		ServiceName: "tracking-access",
		Server:      ServerConfig{ListenAddress: ":0"},
		Database:    DatabaseConfig{PrimaryDSN: db.ConnString()},
		Redis:       RedisConfig{Address: redisURL},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Platform.Database.Close)
	t.Cleanup(func() { _ = app.Platform.Cache.Close() })
	admin, member := registerAuditUser(t, app), registerAuditUser(t, app)
	ctx := context.Background()
	if _, err := db.Pool.Exec(ctx, `INSERT INTO membership_organization_members (organization_id,user_id,role,state) VALUES ($1,$2,'member','joined')`, admin.OrganizationID, member.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(ctx, `INSERT INTO membership_workspace_members (workspace_id,user_id,email,full_name,role,state,created_by)
		SELECT $1,user_id,email,full_name,'member','joined',$2 FROM membership_workspace_members WHERE workspace_id=$3 AND user_id=$4`, admin.WorkspaceID, admin.ID, member.WorkspaceID, member.ID); err != nil {
		t.Fatal(err)
	}
	project := func(name string, private bool) int64 {
		t.Helper()
		var id int64
		if err := db.Pool.QueryRow(ctx, `INSERT INTO catalog_projects (workspace_id,name,active,is_private,created_by)
			VALUES ($1,$2,true,$3,$4) RETURNING id`, admin.WorkspaceID, name, private, admin.ID).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	hidden, public, assigned := project("hidden", true), project("public", false), project("assigned", true)
	if _, err := db.Pool.Exec(ctx, `INSERT INTO catalog_project_users(project_id,user_id) VALUES ($1,$2)`, assigned, member.ID); err != nil {
		t.Fatal(err)
	}
	base := "/api/v9/workspaces/" + intToString(admin.WorkspaceID) + "/time_entries"
	create := func(auth string, projectID int64, want int) int64 {
		t.Helper()
		payload := trackapi.GithubComTogglTogglApiInternalModelsTimeEntry{
			ProjectId: lo.ToPtr(int(projectID)),
			Start:     lo.ToPtr("2026-10-05T10:00:00Z"),
			Duration:  lo.ToPtr(60),
		}
		res := performAuthorizedJSONRequest(t, app, http.MethodPost, base, payload, auth)
		if res.Code != want {
			t.Errorf("create project %d: want %d, got %d %s", projectID, want, res.Code, res.Body)
			return 0
		}
		if want != http.StatusOK {
			return 0
		}
		var entry struct {
			ID int64 `json:"id"`
		}
		mustDecodeJSON(t, res.Body.Bytes(), &entry)
		return entry.ID
	}
	create(admin.Authorization, hidden, http.StatusOK)
	create(member.Authorization, hidden, http.StatusForbidden)
	first := create(member.Authorization, public, http.StatusOK)
	second := create(member.Authorization, assigned, http.StatusOK)
	path := base + "/" + intToString(first)
	update := trackapi.GithubComTogglTogglApiInternalModelsTimeEntry{Pid: lo.ToPtr(int(hidden))}
	put := performAuthorizedJSONRequest(t, app, http.MethodPut, path, update, member.Authorization)
	if put.Code != http.StatusForbidden {
		t.Errorf("update: %d %s", put.Code, put.Body)
	}
	operations := []trackapi.TimeentryPatchInput{{
		Op: lo.ToPtr("replace"), Path: lo.ToPtr("/project_id"), Value: hidden,
	}}
	patch := performAuthorizedJSONRequest(t, app, http.MethodPatch, path+","+intToString(second), operations, member.Authorization)
	if patch.Code != http.StatusOK {
		t.Fatalf("patch: %d %s", patch.Code, patch.Body)
	}
	var result trackapi.TimeentryPatchOutput
	mustDecodeJSON(t, patch.Body.Bytes(), &result)
	if len(lo.FromPtr(result.Success)) != 0 || len(lo.FromPtr(result.Failure)) != 2 {
		t.Errorf("expected two failures: %s", patch.Body)
	}
	var count int
	if err := db.Pool.QueryRow(ctx, `SELECT count(*) FROM tracking_time_entries WHERE workspace_id=$1 AND user_id=$2 AND project_id=$3`, admin.WorkspaceID, member.ID, hidden).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("member wrote %d entries to hidden project", count)
	}

	if _, err := db.Pool.Exec(ctx, `
		WITH team AS (
			INSERT INTO catalog_groups (organization_id,name) VALUES ($1,'Tracking') RETURNING id
		), membership AS (
			INSERT INTO catalog_group_members (group_id,user_id) SELECT id,$2 FROM team
		)
		INSERT INTO catalog_project_groups (workspace_id,project_id,group_id) SELECT $3,$4,id FROM team`,
		admin.OrganizationID, member.ID, admin.WorkspaceID, hidden); err != nil {
		t.Fatal(err)
	}
	create(member.Authorization, hidden, http.StatusOK)
}
