package bootstrap

import (
	"net/http"
	"os"
	"slices"
	"testing"

	"opentoggl/backend/apps/backend/internal/testsupport/pgtest"
)

func TestPublicMemberRoutes(t *testing.T) {
	db := pgtest.Open(t)
	redisURL := os.Getenv("REDIS_URL")
	if redisURL == "" {
		redisURL = "redis://127.0.0.1:6379/0"
	}
	app, err := NewApp(Config{
		ServiceName: "member-routes",
		Server:      ServerConfig{ListenAddress: ":0"},
		Database:    DatabaseConfig{PrimaryDSN: db.ConnString()},
		Redis:       RedisConfig{Address: redisURL},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Platform.Database.Close)
	t.Cleanup(func() { _ = app.Platform.Cache.Close() })
	owner, member := registerAuditUser(t, app), registerAuditUser(t, app)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Pool.Exec(t.Context(), query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("insert into membership_organization_members (organization_id,user_id,role,state) values ($1,$2,'member','joined')", owner.OrganizationID, member.ID)
	exec("insert into membership_workspace_members (workspace_id,user_id,email,full_name,role,state) select $1,id,email,'Reader','member','joined' from identity_users where id=$2", owner.WorkspaceID, member.ID)
	exec("update tenant_workspaces set only_admins_see_team_dashboard=false, only_admins_may_create_projects=false where id=$1", owner.WorkspaceID)
	wid := intToString(owner.WorkspaceID)
	base := "/api/v9/workspaces/" + wid
	org := "/api/v9/organizations/" + intToString(owner.OrganizationID)
	request := func(method, path string, body any, status int) []byte {
		t.Helper()
		res := performAuthorizedJSONRequest(t, app, method, path, body, member.Authorization)
		if res.Code != status {
			t.Errorf("%s %s expected %d got %d %s", method, path, status, res.Code, res.Body)
			return nil
		}
		return res.Body.Bytes()
	}
	for _, path := range []string{"/api/v9/workspaces/plans", base + "/preferences", base + "/timesheets", base + "/track_reminders"} {
		request(http.MethodGet, path, nil, 200)
	}
	for _, action := range []string{"accept", "reject"} {
		request(http.MethodPost, "/api/v9/organizations/invitations/missing/"+action, nil, 404)
	}
	request(http.MethodGet, "/webhooks/api/v1/limits/"+wid, nil, 403)
	request(http.MethodPost, "/webhooks/api/v1/ping/"+wid+"/1", nil, 403)
	request(http.MethodGet, "/webhooks/api/v1/validate/"+wid+"/1/test", nil, 403)
	request(http.MethodPost, base+"/clients", auditTestPayload{"Member client"}, 200)
	for _, path := range []string{base + "/clients", "/api/v9/me/clients"} {
		if body := request(http.MethodGet, path, nil, 200); body != nil {
			var clients []auditTestPayload
			mustDecodeJSON(t, body, &clients)
			if !slices.Contains(clients, auditTestPayload{"Member client"}) {
				t.Errorf("missing client at %s: %s", path, body)
			}
		}
	}
	hidden := createAuditProject(t, app, owner, "Private")
	exec("update catalog_projects set is_private=true where id=$1", hidden)
	exec("insert into catalog_project_users (project_id,user_id) values ($1,$2) on conflict do nothing", hidden, owner.ID)
	for _, path := range []string{base + "/project_users", base + "/project_users?project_ids=" + intToString(hidden)} {
		var entries []struct {
			ProjectID int64 `json:"project_id"`
		}
		mustDecodeJSON(t, request(http.MethodGet, path, nil, 200), &entries)
		if len(entries) != 0 {
			t.Errorf("private project membership visible at %s: %+v", path, entries)
		}
	}
	type role struct {
		ID           int64
		Admin, Owner bool
		Role         string
		Permissions  []string
	}
	for _, list := range []struct {
		path   string
		id     int64
		wanted string
	}{{"organizations", owner.OrganizationID, ""}, {"workspaces", owner.WorkspaceID, "member"}} {
		var rows []role
		mustDecodeJSON(t, request(http.MethodGet, "/api/v9/me/"+list.path, nil, 200), &rows)
		i := slices.IndexFunc(rows, func(r role) bool { return r.ID == list.id })
		if i < 0 || rows[i].Admin || rows[i].Owner || rows[i].Role != list.wanted || slices.Contains(rows[i].Permissions, "admin") {
			t.Errorf("%s member roles: %+v", list.path, rows)
		}
	}
	for _, path := range []string{base, org} {
		if body := request(http.MethodGet, path, nil, 200); body != nil {
			var row role
			mustDecodeJSON(t, body, &row)
			if row.Admin || row.ID == 0 || path == base && row.Role != "member" {
				t.Errorf("bad detail role %s: %+v", path, row)
			}
		}
	}
	if body := request(http.MethodGet, base+"/users", nil, 200); body != nil {
		var users []map[string]any
		mustDecodeJSON(t, body, &users)
		if len(users) != 2 {
			t.Errorf("directory: %s", body)
		}
		for _, u := range users {
			if len(u) != 2 || u["id"] == nil || u["fullname"] == nil {
				t.Errorf("excess directory fields: %v", u)
			}
		}
	}
	exec("update tenant_workspaces set only_admins_see_team_dashboard=true where id=$1", owner.WorkspaceID)
	request(http.MethodGet, base+"/users", nil, 403)
	request(http.MethodDelete, "/api/v9/organizations/"+intToString(member.OrganizationID)+"/users/leave", nil, 409)
	exec("update membership_workspace_members set state='disabled' where workspace_id=$1 and user_id=$2", member.WorkspaceID, member.ID)
	request(http.MethodDelete, org+"/users/leave", nil, 409)
	request(http.MethodGet, base, nil, 200)
	exec("update membership_workspace_members set state='restored' where workspace_id=$1 and user_id=$2", member.WorkspaceID, member.ID)
	exec("update web_user_homes set organization_id=$1,workspace_id=$2 where user_id=$3", owner.OrganizationID, owner.WorkspaceID, member.ID)
	exec("update identity_users set default_workspace_id=$1 where id=$2", owner.WorkspaceID, member.ID)
	request(http.MethodDelete, org+"/users/leave", nil, 200)
	request(http.MethodGet, base, nil, 403)
	var valid bool
	err = db.Pool.QueryRow(t.Context(), `select m.state='inactive' and h.workspace_id=$3 and u.default_workspace_id=$3
 from membership_organization_members m join web_user_homes h using(user_id) join identity_users u on u.id=m.user_id
 where m.organization_id=$1 and m.user_id=$2`, owner.OrganizationID, member.ID, member.WorkspaceID).Scan(&valid)
	if err != nil || !valid {
		t.Errorf("invalid membership or home after leave: %v", err)
	}
}
