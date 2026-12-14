package bootstrap

import (
	"context"
	"net/http"
	"os"
	"testing"

	"opentoggl/backend/apps/backend/internal/testsupport/pgtest"
)

func TestWorkspaceMemberSeesOnlyPublicAndAssignedProjects(t *testing.T) {
	database := pgtest.Open(t)
	redisURL := os.Getenv("REDIS_URL")
	if redisURL == "" {
		redisURL = "redis://127.0.0.1:6379/0"
	}
	app, err := NewApp(Config{
		ServiceName: "opentoggl-api",
		Server:      ServerConfig{ListenAddress: ":0"},
		Database:    DatabaseConfig{PrimaryDSN: database.ConnString()},
		Redis:       RedisConfig{Address: redisURL},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Platform.Database.Close)

	adminEmail := uniqueTestEmail("project-access-admin")
	memberEmail := uniqueTestEmail("project-access-member")
	admin := performJSONRequest(t, app, http.MethodPost, "/web/v1/auth/register", map[string]any{
		"email": adminEmail, "fullname": "Admin", "password": "secret1",
	}, "")
	member := performJSONRequest(t, app, http.MethodPost, "/web/v1/auth/register", map[string]any{
		"email": memberEmail, "fullname": "Member", "password": "secret1",
	}, "")
	if admin.Code != http.StatusCreated || member.Code != http.StatusCreated {
		t.Fatalf("registration failed: admin=%d member=%d", admin.Code, member.Code)
	}
	var adminBody, memberBody struct {
		User struct {
			ID int64 `json:"id"`
		} `json:"user"`
		CurrentWorkspaceID    *int64 `json:"current_workspace_id"`
		CurrentOrganizationID *int64 `json:"current_organization_id"`
	}
	mustDecodeJSON(t, admin.Body.Bytes(), &adminBody)
	mustDecodeJSON(t, member.Body.Bytes(), &memberBody)
	workspaceID := *adminBody.CurrentWorkspaceID
	organizationID := *adminBody.CurrentOrganizationID
	_, err = database.Pool.Exec(context.Background(),
		`INSERT INTO membership_organization_members (organization_id, user_id, role, state) VALUES ($1, $2, 'member', 'joined')`,
		organizationID, memberBody.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = database.Pool.Exec(context.Background(),
		`INSERT INTO membership_workspace_members (workspace_id, user_id, email, full_name, role, state, created_by)
		 VALUES ($1, $2, $3, 'Member', 'member', 'joined', $4)`,
		workspaceID, memberBody.User.ID, memberEmail, adminBody.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	var hiddenID, assignedID, publicID int64
	for _, item := range []struct {
		name    string
		private bool
		id      *int64
	}{
		{"Hidden", true, &hiddenID}, {"Assigned", true, &assignedID}, {"Public", false, &publicID},
	} {
		err = database.Pool.QueryRow(context.Background(),
			`INSERT INTO catalog_projects (workspace_id, name, active, is_private, created_by)
			 VALUES ($1, $2, true, $3, $4) RETURNING id`,
			workspaceID, item.name, item.private, adminBody.User.ID).Scan(item.id)
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err = database.Pool.Exec(context.Background(),
		`INSERT INTO catalog_project_users (project_id, user_id)
		 VALUES ($1, $2)`, assignedID, memberBody.User.ID)
	if err != nil {
		t.Fatal(err)
	}

	memberAuth := basicAuthorization(memberEmail, "secret1")
	session := performJSONRequest(t, app, http.MethodGet, "/web/v1/session", nil, member.Header().Get("Set-Cookie"))
	if session.Code != http.StatusOK {
		t.Fatalf("member session: %d %s", session.Code, session.Body.String())
	}
	var sessionBody struct {
		Organizations []struct {
			ID    int64 `json:"id"`
			Admin bool  `json:"admin"`
		} `json:"organizations"`
		Workspaces []struct {
			ID    int64  `json:"id"`
			Admin bool   `json:"admin"`
			Role  string `json:"role"`
		} `json:"workspaces"`
	}
	mustDecodeJSON(t, session.Body.Bytes(), &sessionBody)
	foundWorkspace := false
	for _, workspace := range sessionBody.Workspaces {
		if workspace.ID != workspaceID {
			continue
		}
		foundWorkspace = true
		if workspace.Admin || workspace.Role != "member" {
			t.Fatalf("member session has admin role: %+v", workspace)
		}
	}
	if !foundWorkspace {
		t.Fatal("member workspace absent from session")
	}
	foundOrganization := false
	for _, organization := range sessionBody.Organizations {
		if organization.ID != organizationID {
			continue
		}
		foundOrganization = true
		if organization.Admin {
			t.Fatalf("member session has organization admin role: %+v", organization)
		}
	}
	if !foundOrganization {
		t.Fatal("member organization absent from session")
	}
	base := "/api/v9/workspaces/" + intToString(workspaceID)
	list := performAuthorizedJSONRequest(t, app, http.MethodGet, base+"/projects", nil, memberAuth)
	if list.Code != http.StatusOK {
		t.Fatalf("project list: %d %s", list.Code, list.Body.String())
	}
	var projects []struct {
		ID int64 `json:"id"`
	}
	mustDecodeJSON(t, list.Body.Bytes(), &projects)
	seen := make(map[int64]bool, len(projects))
	for _, project := range projects {
		seen[project.ID] = true
	}
	if seen[hiddenID] || !seen[assignedID] || !seen[publicID] {
		t.Fatalf("member project visibility: hidden=%v assigned=%v public=%v", seen[hiddenID], seen[assignedID], seen[publicID])
	}
	for _, task := range []struct {
		projectID int64
		name      string
	}{
		{hiddenID, "Hidden task"}, {assignedID, "Assigned task"}, {publicID, "Public task"},
	} {
		if _, err := database.Pool.Exec(context.Background(),
			`INSERT INTO catalog_tasks (workspace_id, project_id, name) VALUES ($1, $2, $3)`,
			workspaceID, task.projectID, task.name); err != nil {
			t.Fatal(err)
		}
	}
	tasks := performAuthorizedJSONRequest(t, app, http.MethodGet, base+"/tasks/basic", nil, memberAuth)
	if tasks.Code != http.StatusOK {
		t.Fatalf("task list: %d %s", tasks.Code, tasks.Body.String())
	}
	var taskBody struct {
		Data []struct {
			Name string `json:"name"`
		} `json:"data"`
	}
	mustDecodeJSON(t, tasks.Body.Bytes(), &taskBody)
	if len(taskBody.Data) != 2 {
		t.Fatalf("member task visibility: %+v", taskBody.Data)
	}
	for _, task := range taskBody.Data {
		if task.Name == "Hidden task" {
			t.Fatal("hidden task leaked")
		}
	}
	if _, err := database.Pool.Exec(context.Background(),
		`INSERT INTO tracking_time_entries (workspace_id, user_id, project_id, description, start_time, stop_time, duration_seconds)
		 VALUES ($1, $2, $3, 'Admin work', '2026-03-23T09:00:00Z', '2026-03-23T10:00:00Z', 3600),
		 ($1, $2, $5, 'Hidden work', '2026-03-23T11:00:00Z', '2026-03-23T12:00:00Z', 3600),
         ($1, $4, $3, 'Member work', '2026-03-23T10:00:00Z', '2026-03-23T10:30:00Z', 1800)`,
		workspaceID, adminBody.User.ID, assignedID, memberBody.User.ID, hiddenID); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		access  string
		seconds int
	}{{"members", 5400}, {"admins", 1800}} {
		if _, err := database.Pool.Exec(context.Background(), "UPDATE tenant_workspaces SET public_project_access=$1 WHERE id=$2", tc.access, workspaceID); err != nil {
			t.Fatal(err)
		}
		for _, endpoint := range []string{"weekly/time_entries", "search/time_entries/totals"} {
			res := performAuthorizedJSONRequest(t, app, http.MethodPost,
				"/reports/api/v3/workspace/"+intToString(workspaceID)+"/"+endpoint,
				map[string]string{"start_date": "2026-03-23", "end_date": "2026-03-29"}, memberAuth)
			if res.Code != http.StatusOK {
				t.Fatalf("%s: %d %s", endpoint, res.Code, res.Body.String())
			}
			var body struct {
				Totals struct {
					Seconds int `json:"seconds"`
				} `json:"totals"`
				Seconds int `json:"seconds"`
			}
			mustDecodeJSON(t, res.Body.Bytes(), &body)
			seconds := body.Totals.Seconds
			if endpoint == "search/time_entries/totals" {
				seconds = body.Seconds
			}
			if seconds != tc.seconds {
				t.Errorf("%s %s: want %d, got %s", tc.access, endpoint, tc.seconds, res.Body.String())
			}
		}
	}
	hiddenDetail := performAuthorizedJSONRequest(t, app, http.MethodGet, base+"/projects/"+intToString(hiddenID), nil, memberAuth)
	if hiddenDetail.Code != http.StatusForbidden {
		t.Fatalf("hidden project detail: %d %s", hiddenDetail.Code, hiddenDetail.Body.String())
	}
	for _, tc := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPut, base + "/projects/" + intToString(hiddenID), map[string]any{"name": "Changed"}},
		{http.MethodPost, base + "/project_users", map[string]any{"project_id": hiddenID, "user_id": memberBody.User.ID}},
		{http.MethodGet, base + "/invoices", nil},
		{http.MethodGet, base + "/goals", nil},
		{http.MethodGet, base + "/projects/" + intToString(assignedID) + "/statistics", nil},
		{http.MethodGet, "/web/v1/workspaces/" + intToString(workspaceID) + "/settings", nil},
		{http.MethodGet, "/api/v9/organizations/" + intToString(organizationID) + "/users", nil},
		{http.MethodGet, "/webhooks/api/v1/subscriptions/" + intToString(workspaceID), nil},
	} {
		response := performAuthorizedJSONRequest(t, app, tc.method, tc.path, tc.body, memberAuth)
		if response.Code != http.StatusForbidden {
			t.Errorf("member %s %s: expected 403, got %d: %s", tc.method, tc.path, response.Code, response.Body.String())
		}
	}
}
