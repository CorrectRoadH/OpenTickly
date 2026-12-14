package bootstrap

import (
	"context"
	"encoding/csv"
	"net/http"
	"strings"
	"testing"
	"time"

	publicreportsapi "opentoggl/backend/apps/backend/internal/http/generated/publicreports"
	"opentoggl/backend/apps/backend/internal/testsupport/pgtest"
)

// TestPublicReportsWorkspaceMemberAccess covers OPENTICKLY-DEMO-J: a regular
// workspace member loads every report that labels teammates by name, while a
// user outside the workspace is answered with 403 instead of 500.
func TestPublicReportsWorkspaceMemberAccess(t *testing.T) {
	database := pgtest.Open(t)
	app, err := NewApp(Config{
		ServiceName: "opentoggl-api",
		Server:      ServerConfig{ListenAddress: ":0"},
		Database:    DatabaseConfig{PrimaryDSN: database.ConnString()},
		Redis:       RedisConfig{Address: "redis://127.0.0.1:6379/0"},
	})
	if err != nil {
		t.Fatalf("NewApp returned error: %v", err)
	}
	t.Cleanup(app.Platform.Database.Close)

	type registered struct {
		User struct {
			ID int64 `json:"id"`
		} `json:"user"`
		CurrentWorkspaceID *int64 `json:"current_workspace_id"`
	}
	register := func(email, fullName string) registered {
		response := performJSONRequest(t, app, http.MethodPost, "/web/v1/auth/register", map[string]any{
			"email":    email,
			"fullname": fullName,
			"password": "secret1",
		}, "")
		if response.Code != http.StatusCreated {
			t.Fatalf("expected register status 201, got %d body=%s", response.Code, response.Body.String())
		}
		var body registered
		mustDecodeJSON(t, response.Body.Bytes(), &body)
		return body
	}

	adminEmail := uniqueTestEmail("reports-admin")
	memberEmail := uniqueTestEmail("reports-member")
	admin := register(adminEmail, "Reports Admin")
	member := register(memberEmail, "Reports Member")
	if admin.CurrentWorkspaceID == nil {
		t.Fatal("expected admin current workspace id")
	}
	workspaceID := *admin.CurrentWorkspaceID
	if _, err := database.Pool.Exec(
		context.Background(),
		`INSERT INTO membership_workspace_members (workspace_id, user_id, email, full_name, role, state, created_by)
		 VALUES ($1, $2, $3, $4, 'member', 'joined', $5)`,
		workspaceID, member.User.ID, memberEmail, "Reports Member", admin.User.ID,
	); err != nil {
		t.Fatalf("add member to workspace: %v", err)
	}
	adminAuth := basicAuthorization(adminEmail, "secret1")
	memberAuth := basicAuthorization(memberEmail, "secret1")

	start := time.Date(2026, time.March, 23, 9, 0, 0, 0, time.UTC)
	for _, author := range []string{adminAuth, memberAuth} {
		entry := performAuthorizedJSONRequest(t, app, http.MethodPost,
			"/api/v9/workspaces/"+intToString(workspaceID)+"/time_entries",
			map[string]any{
				"created_with": "reports-member-access-test",
				"duration":     3600,
				"start":        start.Format(time.RFC3339),
				"stop":         start.Add(time.Hour).Format(time.RFC3339),
				"workspace_id": workspaceID,
			},
			author,
		)
		if entry.Code != http.StatusOK {
			t.Fatalf("expected time entry status 200, got %d body=%s", entry.Code, entry.Body.String())
		}
	}

	reportPath := "/reports/api/v3/workspace/" + intToString(workspaceID)
	dateRange := map[string]any{"start_date": "2026-03-23", "end_date": "2026-03-29"}

	weekly := performAuthorizedJSONRequest(t, app, http.MethodPost, reportPath+"/weekly/time_entries", dateRange, memberAuth)
	if weekly.Code != http.StatusOK {
		t.Fatalf("expected member weekly report status 200, got %d body=%s", weekly.Code, weekly.Body.String())
	}
	var weeklyBody publicreportsapi.SavedWeeklyReportData
	mustDecodeJSON(t, weekly.Body.Bytes(), &weeklyBody)
	if weeklyBody.Report == nil {
		t.Fatal("expected weekly rows")
	}
	weeklyNames := map[int64]string{}
	for _, row := range *weeklyBody.Report {
		if row.UserId != nil && row.UserName != nil {
			weeklyNames[int64(*row.UserId)] = *row.UserName
		}
	}
	if weeklyNames[admin.User.ID] != "Reports Admin" || weeklyNames[member.User.ID] != "Reports Member" {
		t.Fatalf("expected weekly rows named for both teammates, got %#v", weeklyNames)
	}

	summary := performAuthorizedJSONRequest(t, app, http.MethodPost, reportPath+"/summary/time_entries", dateRange, memberAuth)
	if summary.Code != http.StatusOK {
		t.Fatalf("expected member summary report status 200, got %d body=%s", summary.Code, summary.Body.String())
	}
	var summaryBody struct {
		Report struct {
			Groups []struct {
				SubGroups map[string]struct {
					Title string `json:"title"`
				} `json:"sub_groups"`
			} `json:"groups"`
		} `json:"report"`
	}
	mustDecodeJSON(t, summary.Body.Bytes(), &summaryBody)
	summaryTitles := map[string]string{}
	for _, group := range summaryBody.Report.Groups {
		for userID, subGroup := range group.SubGroups {
			summaryTitles[userID] = subGroup.Title
		}
	}
	if summaryTitles[intToString(admin.User.ID)] != "Reports Admin" {
		t.Fatalf("expected summary sub group titled Reports Admin, got %#v", summaryTitles)
	}

	// Detailed lists every teammate's entry, the same set Summary totals
	// (issue #166), and labels each row with its author.
	for _, viewer := range []string{adminAuth, memberAuth} {
		detailed := performAuthorizedJSONRequest(t, app, http.MethodPost, reportPath+"/search/time_entries", dateRange, viewer)
		if detailed.Code != http.StatusOK {
			t.Fatalf("expected detailed report status 200, got %d body=%s", detailed.Code, detailed.Body.String())
		}
		var detailedRows []struct {
			UserID   int64  `json:"user_id"`
			Username string `json:"username"`
		}
		mustDecodeJSON(t, detailed.Body.Bytes(), &detailedRows)
		detailedNames := map[int64]string{}
		for _, row := range detailedRows {
			detailedNames[row.UserID] = row.Username
		}
		if len(detailedRows) != 2 || detailedNames[admin.User.ID] != "Reports Admin" || detailedNames[member.User.ID] != "Reports Member" {
			t.Fatalf("expected detailed rows for both teammates, got %s", detailed.Body.String())
		}
	}
	detailedCSV := performAuthorizedJSONRequest(t, app, http.MethodPost, reportPath+"/search/time_entries.csv", dateRange, adminAuth)
	if detailedCSV.Code != http.StatusOK {
		t.Fatalf("expected detailed csv status 200, got %d body=%s", detailedCSV.Code, detailedCSV.Body.String())
	}
	csvRecords, err := csv.NewReader(strings.NewReader(detailedCSV.Body.String())).ReadAll()
	if err != nil {
		t.Fatalf("parse detailed csv: %v", err)
	}
	csvUsers := map[string]bool{}
	for _, record := range csvRecords[1:] {
		csvUsers[record[0]] = true
	}
	if csvRecords[0][0] != "User" || !csvUsers["Reports Admin"] || !csvUsers["Reports Member"] {
		t.Fatalf("expected detailed csv to name each entry's user, got %#v", csvRecords)
	}

	employeeProfitability := "/insights/api/v1/workspace/" + intToString(workspaceID) + "/profitability/employees.csv"
	profitabilityRequest := map[string]any{"currency": "USD", "start_date": "2026-03-23", "end_date": "2026-03-29"}
	profitability := performAuthorizedJSONRequest(t, app, http.MethodPost, employeeProfitability, profitabilityRequest, memberAuth)
	if profitability.Code != http.StatusForbidden {
		t.Fatalf("expected member profitability status 403, got %d", profitability.Code)
	}
	profitability = performAuthorizedJSONRequest(t, app, http.MethodPost, employeeProfitability, profitabilityRequest, adminAuth)
	if profitability.Code != http.StatusOK {
		t.Fatalf("expected admin employee profitability status 200, got %d body=%s", profitability.Code, profitability.Body.String())
	}
	if !strings.Contains(profitability.Body.String(), "Reports Admin") {
		t.Fatalf("expected employee profitability to name teammates, got %s", profitability.Body.String())
	}

	for _, path := range []string{reportPath + "/filters/users", reportPath + "/search/users"} {
		users := performAuthorizedJSONRequest(t, app, http.MethodPost, path, map[string]any{}, memberAuth)
		if users.Code != http.StatusOK {
			t.Fatalf("expected member %s status 200, got %d body=%s", path, users.Code, users.Body.String())
		}
		var usersBody []publicreportsapi.DtoUserFilterResponse
		mustDecodeJSON(t, users.Body.Bytes(), &usersBody)
		names := map[int64]string{}
		for _, entry := range usersBody {
			if entry.Id != nil && entry.Name != nil {
				names[int64(*entry.Id)] = *entry.Name
			}
		}
		if names[admin.User.ID] != "Reports Admin" || names[member.User.ID] != "Reports Member" {
			t.Fatalf("expected %s to list both teammates, got %#v", path, names)
		}
	}

	trends := performAuthorizedJSONRequest(t, app, http.MethodPost, reportPath+"/data_trends/users", dateRange, memberAuth)
	if trends.Code != http.StatusOK {
		t.Fatalf("expected member users data trends status 200, got %d body=%s", trends.Code, trends.Body.String())
	}
	if !strings.Contains(trends.Body.String(), "Reports Admin") {
		t.Fatalf("expected users data trends to name teammates, got %s", trends.Body.String())
	}

	outsiderEmail := uniqueTestEmail("reports-outsider")
	register(outsiderEmail, "Reports Outsider")
	outsiderAuth := basicAuthorization(outsiderEmail, "secret1")
	for _, request := range []struct {
		path string
		body map[string]any
	}{
		{reportPath + "/weekly/time_entries", dateRange},
		{reportPath + "/summary/time_entries", dateRange},
		{reportPath + "/search/time_entries", dateRange},
		{employeeProfitability, profitabilityRequest},
		{reportPath + "/filters/users", map[string]any{}},
		{reportPath + "/search/users", map[string]any{}},
		{reportPath + "/data_trends/users", dateRange},
	} {
		denied := performAuthorizedJSONRequest(t, app, http.MethodPost, request.path, request.body, outsiderAuth)
		if denied.Code != http.StatusForbidden {
			t.Fatalf("expected outsider %s status 403, got %d body=%s", request.path, denied.Code, denied.Body.String())
		}
	}
}
