package bootstrap

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"
)

type relatedDataBody struct {
	Email    string `json:"email"`
	Projects []struct {
		ID     int64 `json:"id"`
		Active bool  `json:"active"`
	} `json:"projects"`
	Clients []struct {
		ID int64 `json:"id"`
	} `json:"clients"`
	Tags []struct {
		ID int64 `json:"id"`
	} `json:"tags"`
	Tasks []struct {
		ProjectID int64 `json:"project_id"`
	} `json:"tasks"`
	TimeEntries []struct {
		Description string `json:"description"`
	} `json:"time_entries"`
	Workspaces []struct {
		ID             int64 `json:"id"`
		OrganizationID int64 `json:"organization_id"`
		Admin          bool  `json:"admin"`
	} `json:"workspaces"`
}

func getRelatedData(t *testing.T, app *App, authorization string) relatedDataBody {
	t.Helper()
	response := performAuthorizedJSONRequest(t, app, http.MethodGet, "/api/v9/me?with_related_data=true", nil, authorization)
	if response.Code != http.StatusOK {
		t.Fatalf("related data: %d %s", response.Code, response.Body)
	}
	var body relatedDataBody
	mustDecodeJSON(t, response.Body.Bytes(), &body)
	return body
}

func TestMeOmitsRelatedDataUnlessRequested(t *testing.T) {
	app := newAuditSecurityApp(t)
	user := registerAuditUser(t, app)
	related := []string{"clients", "projects", "tags", "tasks", "time_entries", "workspaces"}

	for _, query := range []string{"", "?with_related_data=false"} {
		response := performAuthorizedJSONRequest(t, app, http.MethodGet, "/api/v9/me"+query, nil, user.Authorization)
		var body map[string]json.RawMessage
		mustDecodeJSON(t, response.Body.Bytes(), &body)
		for _, key := range related {
			if _, present := body[key]; present {
				t.Fatalf("%q returned unrequested %s", query, key)
			}
		}
	}

	response := performAuthorizedJSONRequest(t, app, http.MethodGet, "/api/v9/me?with_related_data=true", nil, user.Authorization)
	var body map[string]json.RawMessage
	mustDecodeJSON(t, response.Body.Bytes(), &body)
	for _, key := range related[:5] {
		if value, present := body[key]; present {
			t.Fatalf("empty %s must be omitted, got %q", key, value)
		}
	}
	if _, present := body["workspaces"]; !present {
		t.Fatal("related data omitted non-empty workspaces")
	}
	if _, present := body["api_token"]; !present {
		t.Fatal("related data dropped the user fields")
	}
}

func TestMeReturnsAllRelatedData(t *testing.T) {
	app := newAuditSecurityApp(t)
	user := registerAuditUser(t, app)
	base := fmt.Sprintf("/api/v9/workspaces/%d", user.WorkspaceID)
	projectID := createAuditProject(t, app, user, "Active")
	archivedID := createAuditProject(t, app, user, "Archived")
	pool := app.Platform.Database.Pool()
	for _, statement := range []string{
		fmt.Sprintf("update catalog_projects set active = false where id = %d", archivedID),
		fmt.Sprintf("insert into catalog_tasks (workspace_id, project_id, name, created_by) select %d, %d, 'Task ' || n, %d from generate_series(1, 201) n", user.WorkspaceID, projectID, user.ID),
	} {
		if _, err := pool.Exec(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}
	for _, resource := range []string{"clients", "tags"} {
		response := performAuthorizedJSONRequest(t, app, http.MethodPost, base+"/"+resource, auditTestPayload{"Named"}, user.Authorization)
		if response.Code != http.StatusOK {
			t.Fatalf("create %s: %d %s", resource, response.Code, response.Body)
		}
	}
	for description, start := range map[string]time.Time{
		"recent": time.Now().UTC().Add(-time.Hour),
		"old":    time.Now().UTC().AddDate(0, 0, -30),
	} {
		response := performAuthorizedJSONRequest(t, app, http.MethodPost, base+"/time_entries", map[string]any{
			"created_with": "test", "description": description, "duration": 60,
			"start": start.Format(time.RFC3339), "workspace_id": user.WorkspaceID,
		}, user.Authorization)
		if response.Code != http.StatusOK {
			t.Fatalf("create entry: %d %s", response.Code, response.Body)
		}
	}

	body := getRelatedData(t, app, user.Authorization)
	active := map[int64]bool{}
	for _, project := range body.Projects {
		active[project.ID] = project.Active
	}
	if len(active) != 2 || !active[projectID] || active[archivedID] {
		t.Fatalf("expected active and archived projects, got %v", active)
	}
	if len(body.Tasks) != 201 || len(body.Clients) != 1 || len(body.Tags) != 1 {
		t.Fatalf("tasks=%d clients=%d tags=%d", len(body.Tasks), len(body.Clients), len(body.Tags))
	}
	if len(body.TimeEntries) != 1 || body.TimeEntries[0].Description != "recent" {
		t.Fatalf("expected only the recent entry, got %+v", body.TimeEntries)
	}
	if len(body.Workspaces) != 1 || body.Workspaces[0].ID != user.WorkspaceID ||
		body.Workspaces[0].OrganizationID != user.OrganizationID || !body.Workspaces[0].Admin {
		t.Fatalf("unexpected workspaces %+v", body.Workspaces)
	}
}

func TestMeRelatedDataHidesPrivateProjectsFromMembers(t *testing.T) {
	app := newAuditSecurityApp(t)
	owner, member := registerAuditUser(t, app), registerAuditUser(t, app)
	hiddenID := createAuditProject(t, app, owner, "Hidden")
	publicID := createAuditProject(t, app, owner, "Public")
	for _, statement := range []string{
		fmt.Sprintf("update catalog_projects set is_private = (id = %d) where id in (%d, %d)", hiddenID, hiddenID, publicID),
		fmt.Sprintf("insert into membership_organization_members (organization_id, user_id, role, state) values (%d, %d, 'member', 'joined')", owner.OrganizationID, member.ID),
		fmt.Sprintf("insert into membership_workspace_members (workspace_id, user_id, email, full_name, role, state, created_by) select %d, id, email, 'Member', 'member', 'joined', %d from identity_users where id = %d", owner.WorkspaceID, owner.ID, member.ID),
		fmt.Sprintf("insert into catalog_tasks (workspace_id, project_id, name, created_by) values (%d, %d, 'Hidden task', %d)", owner.WorkspaceID, hiddenID, owner.ID),
	} {
		if _, err := app.Platform.Database.Pool().Exec(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}

	body := getRelatedData(t, app, member.Authorization)
	if len(body.Workspaces) != 2 {
		t.Fatalf("expected both workspaces, got %+v", body.Workspaces)
	}
	if len(body.Projects) != 1 || body.Projects[0].ID != publicID || len(body.Tasks) != 0 {
		t.Fatalf("member saw private data: %+v %+v", body.Projects, body.Tasks)
	}
}
