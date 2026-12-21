package bootstrap

import (
	"net/http"
	"os"
	"testing"
	"time"

	catalog "opentoggl/backend/apps/backend/internal/catalog/application"
	reportsapi "opentoggl/backend/apps/backend/internal/http/generated/publicreports"
	trackapi "opentoggl/backend/apps/backend/internal/http/generated/publictrack"
	webapi "opentoggl/backend/apps/backend/internal/http/generated/web"
	"opentoggl/backend/apps/backend/internal/testsupport/pgtest"

	openapitypes "github.com/oapi-codegen/runtime/types"
	"github.com/samber/lo"
)

func TestPublicBillableRatesFeedProjectAndReports(t *testing.T) {
	db := pgtest.Open(t)
	redisURL := os.Getenv("REDIS_URL")
	if redisURL == "" {
		redisURL = "redis://127.0.0.1:6379/15"
	}
	app, err := NewApp(Config{
		ServiceName: "billable-rates-test",
		Server:      ServerConfig{ListenAddress: ":0"},
		Database:    DatabaseConfig{PrimaryDSN: db.ConnString()},
		Redis:       RedisConfig{Address: redisURL},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Platform.Database.Close)
	email := uniqueTestEmail("billable-rates")
	register := performJSONRequest(t, app, http.MethodPost, "/web/v1/auth/register",
		webapi.RegisterRequest{Email: openapitypes.Email(email), Fullname: lo.ToPtr("Rates Owner"), Password: "secret1"}, "")
	if register.Code != http.StatusCreated {
		t.Fatalf("register: %d %s", register.Code, register.Body.String())
	}
	var session struct {
		WorkspaceID int64 `json:"current_workspace_id"`
	}
	mustDecodeJSON(t, register.Body.Bytes(), &session)
	auth := basicAuthorization(email, "secret1")
	workspace := "/api/v9/workspaces/" + intToString(session.WorkspaceID)
	request := func(method, path string, body any, status int) []byte {
		t.Helper()
		response := performAuthorizedJSONRequest(t, app, method, path, body, auth)
		if response.Code != status {
			t.Fatalf("%s %s: %d %s", method, path, response.Code, response.Body.String())
		}
		return response.Body.Bytes()
	}

	request(http.MethodPut, workspace, trackapi.WorkspacePayload{DefaultCurrency: lo.ToPtr("EUR")}, http.StatusOK)
	project := request(http.MethodPost, workspace+"/projects",
		trackapi.ProjectPayload{Name: lo.ToPtr("Rated project"), Billable: lo.ToPtr(true)}, http.StatusOK)
	var projectBody trackapi.GithubComTogglTogglApiInternalModelsProject
	mustDecodeJSON(t, project, &projectBody)
	projectID := int64(lo.FromPtr(projectBody.Id))
	projectPath := workspace + "/projects/" + intToString(projectID)
	assertProject := func(body []byte, rate float32, currency string) {
		t.Helper()
		var result trackapi.GithubComTogglTogglApiInternalModelsProject
		mustDecodeJSON(t, body, &result)
		if result.Rate == nil || *result.Rate != rate || lo.FromPtr(result.Currency) != currency || result.RateLastUpdated == nil {
			t.Fatalf("project rate, currency, or updated date missing: %s", body)
		}
	}
	assertProject(request(http.MethodPut, projectPath, trackapi.ProjectPayload{
		Rate: lo.ToPtr(float32(92)), Currency: lo.ToPtr("EUR"),
	}, http.StatusOK), 92, "EUR")
	assertProject(request(http.MethodGet, projectPath, nil, http.StatusOK), 92, "EUR")

	start := time.Now().UTC().Truncate(24 * time.Hour).Add(-10 * 24 * time.Hour)
	createRate := func(level string, id int64, amount float32, effective time.Time, mode *trackapi.RatesCreationRequestMode) {
		t.Helper()
		request(http.MethodPost, workspace+"/rates", trackapi.RatesCreationRequest{
			Level: trackapi.RatesCreationRequestLevel(level), LevelId: int(id), Amount: &amount,
			Type: lo.ToPtr("billable_rates"), Start: lo.ToPtr(effective.Format(time.RFC3339)),
			Mode: mode,
		}, http.StatusCreated)
	}
	createRate("project", projectID, 100, start.Add(-time.Hour), lo.ToPtr(trackapi.RatesCreationRequestMode("override-all")))
	assertProject(request(http.MethodGet, projectPath, nil, http.StatusOK), 100, "EUR")

	var memberID, userID, taskID int64
	if err := db.Pool.QueryRow(t.Context(), "select id, user_id from membership_workspace_members where workspace_id = $1", session.WorkspaceID).Scan(&memberID, &userID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(t.Context(), "insert into catalog_project_users (project_id, user_id) values ($1, $2) on conflict do nothing", projectID, userID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(t.Context(), "insert into catalog_tasks (workspace_id, project_id, name) values ($1, $2, 'Rated task') returning id", session.WorkspaceID, projectID).Scan(&taskID); err != nil {
		t.Fatal(err)
	}
	createRate("workspace", session.WorkspaceID, 20, start, nil)
	createRate("workspace_user", memberID, 40, start.Add(time.Hour), nil)
	createRate("project_user", catalog.EncodeProjectUserID(projectID, userID), 120, start.Add(3*time.Hour), nil)
	createRate("task", taskID, 150, start.Add(4*time.Hour), nil)
	for i := range 5 {
		entryStart := start.Add(time.Duration(i) * time.Hour)
		var projectIDArg, taskIDArg *int64
		if i >= 2 {
			projectIDArg = &projectID
		}
		if i == 4 {
			taskIDArg = &taskID
		}
		if _, err := db.Pool.Exec(t.Context(), `
			insert into tracking_time_entries (workspace_id, user_id, project_id, task_id, billable, start_time, stop_time, duration_seconds)
			values ($1, $2, $3, $4, true, $5, $6, 3600)`,
			session.WorkspaceID, userID, projectIDArg, taskIDArg, entryStart, entryStart.Add(time.Hour),
		); err != nil {
			t.Fatal(err)
		}
	}

	date := start.Format("2006-01-02")
	reportPath := "/reports/api/v3/workspace/" + intToString(session.WorkspaceID)
	query := reportsapi.BasePost{StartDate: &date, EndDate: &date}
	const wantCents = 43000
	for _, endpoint := range []string{"/summary/time_entries", "/weekly/time_entries"} {
		body := request(http.MethodPost, reportPath+endpoint, query, http.StatusOK)
		var result reportsapi.SavedWeeklyReportData
		if endpoint == "/summary/time_entries" {
			var summary reportsapi.SavedSummaryReportData
			mustDecodeJSON(t, body, &summary)
			result.Totals = summary.Totals
		} else {
			mustDecodeJSON(t, body, &result)
			for _, row := range lo.FromPtr(result.Report) {
				if lo.FromPtr(row.Currency) != "EUR" || row.HourlyRateInCents != nil {
					t.Errorf("expected EUR and a mixed hourly rate: %+v", row)
				}
			}
		}
		if result.Totals == nil || lo.FromPtr(result.Totals.BillableAmountInCents) != wantCents {
			t.Errorf("%s: expected %d cents, got %s", endpoint, wantCents, body)
		}
	}
	checkProfitability := func(want int) {
		t.Helper()
		body := request(http.MethodPost, reportPath+"/profitability/projects", reportsapi.DtoProjectProfitability{
			Currency: "USD", StartDate: &date, EndDate: &date, ProjectIds: lo.ToPtr([]int{int(projectID)}),
		}, http.StatusOK)
		var result reportsapi.ProjectsReport
		mustDecodeJSON(t, body, &result)
		rows := lo.FromPtr(result.Table)
		if len(rows) != 1 || lo.FromPtr(rows[0].Earnings) != want || lo.FromPtr(result.Currency) != "EUR" {
			t.Errorf("expected earnings of %d cents in EUR: %s", want, body)
		}
	}
	checkProfitability(37000)
	request(http.MethodPost, workspace+"/rates", trackapi.RatesCreationRequest{
		Level: "project", LevelId: int(projectID), Amount: lo.ToPtr(float32(200)),
		Type: lo.ToPtr("billable_rates"), Mode: lo.ToPtr(trackapi.RatesCreationRequestMode("override-all")),
	}, http.StatusCreated)
	checkProfitability(47000)
	totalsBody := request(http.MethodPost, reportPath+"/search/time_entries/totals", query, http.StatusOK)
	var totals reportsapi.TotalsReportData
	mustDecodeJSON(t, totalsBody, &totals)
	if lo.FromPtr(totals.BillableAmountInCents) != 53000 {
		t.Errorf("totals did not match effective rates: %s", totalsBody)
	}
	for _, endpoint := range []string{"projects", "clients", "users"} {
		body := request(http.MethodPost, reportPath+"/data_trends/"+endpoint, reportsapi.BaseDataTrendsPost{
			StartDate: &date, EndDate: &date, Currency: lo.ToPtr("USD"),
		}, http.StatusOK)
		type earningsRow struct {
			Earnings int `json:"earnings"`
		}
		var trend struct {
			Currency string `json:"currency"`
			Graph    struct {
				Data []struct {
					Projects []earningsRow `json:"projects"`
					Clients  []earningsRow `json:"clients"`
					Users    []earningsRow `json:"users"`
				} `json:"data"`
			} `json:"graph"`
		}
		mustDecodeJSON(t, body, &trend)
		earnings := 0
		for _, day := range trend.Graph.Data {
			for _, group := range [][]earningsRow{day.Projects, day.Clients, day.Users} {
				for _, row := range group {
					earnings += row.Earnings
				}
			}
		}
		if earnings != 53000 || trend.Currency != "EUR" {
			t.Errorf("%s trend had wrong earnings or currency: %s", endpoint, body)
		}
	}

	newProject := request(http.MethodPost, workspace+"/projects", trackapi.ProjectPayload{
		Name: lo.ToPtr("Project with initial rate"), IsPrivate: lo.ToPtr(false), Rate: lo.ToPtr(float32(123)), Currency: lo.ToPtr("EUR"),
	}, http.StatusOK)
	assertProject(newProject, 123, "EUR")
	mustDecodeJSON(t, newProject, &projectBody)
	newProjectID := lo.FromPtr(projectBody.Id)
	memberPath := workspace + "/project_users"
	member := request(http.MethodPost, memberPath, trackapi.UserPostPayload{
		ProjectId: &newProjectID, UserId: lo.ToPtr(int(userID)), Manager: lo.ToPtr(true),
		Rate: lo.ToPtr(float32(88)), LaborCost: lo.ToPtr(float32(25)),
	}, http.StatusOK)
	assertMember := func(body []byte, rate, cost float32) {
		t.Helper()
		var result trackapi.ModelsProjectUser
		mustDecodeJSON(t, body, &result)
		if lo.FromPtr(result.Rate) != rate || lo.FromPtr(result.LaborCost) != cost ||
			result.RateLastUpdated == nil || result.LaborCostLastUpdated == nil || !lo.FromPtr(result.Manager) {
			t.Errorf("project member rate or cost not reflected: %s", body)
		}
	}
	assertMember(member, 88, 25)
	memberIDPath := memberPath + "/" + intToString(catalog.EncodeProjectUserID(int64(newProjectID), userID))
	assertMember(request(http.MethodPut, memberIDPath, trackapi.UserPutPayload{
		Rate: lo.ToPtr(float32(94)), LaborCost: lo.ToPtr(float32(31)),
	}, http.StatusOK), 94, 31)

	readerEmail := uniqueTestEmail("rate-reader")
	reader := performJSONRequest(t, app, http.MethodPost, "/web/v1/auth/register",
		webapi.RegisterRequest{Email: openapitypes.Email(readerEmail), Fullname: lo.ToPtr("Rate Reader"), Password: "secret1"}, "")
	if reader.Code != http.StatusCreated {
		t.Fatalf("register reader: %d %s", reader.Code, reader.Body.String())
	}
	if _, err := db.Pool.Exec(t.Context(), `
		insert into membership_workspace_members (workspace_id, user_id, email, role, state)
		select $1, id, email, 'member', 'joined' from identity_users where email = $2
	`, session.WorkspaceID, readerEmail); err != nil {
		t.Fatal(err)
	}
	readerAuth := basicAuthorization(readerEmail, "secret1")
	visible := performAuthorizedJSONRequest(t, app, http.MethodGet,
		memberPath+"?project_ids="+intToString(int64(newProjectID)), nil, readerAuth)
	var visibleMembers []trackapi.ModelsProjectUser
	mustDecodeJSON(t, visible.Body.Bytes(), &visibleMembers)
	if visible.Code != http.StatusOK || len(visibleMembers) != 1 ||
		lo.FromPtr(visibleMembers[0].Rate) != 94 || visibleMembers[0].LaborCost != nil {
		t.Errorf("workspace member should see the billable rate without labor cost: %d %s", visible.Code, visible.Body.String())
	}
	denied := performAuthorizedJSONRequest(t, app, http.MethodPut, memberIDPath,
		trackapi.UserPutPayload{LaborCost: lo.ToPtr(float32(1))}, readerAuth)
	if denied.Code != http.StatusForbidden {
		t.Errorf("workspace member could modify labor cost: %d %s", denied.Code, denied.Body.String())
	}

	settingsBody := request(http.MethodPut, workspace, trackapi.WorkspacePayload{
		DefaultCurrency: lo.ToPtr("GBP"), DefaultHourlyRate: lo.ToPtr(float32(0)),
	}, http.StatusOK)
	var settings trackapi.GithubComTogglTogglApiInternalModelsWorkspace
	mustDecodeJSON(t, settingsBody, &settings)
	if lo.FromPtr(settings.DefaultCurrency) != "GBP" || lo.FromPtr(settings.DefaultHourlyRate) != 0 {
		t.Errorf("workspace billing settings not saved: %s", settingsBody)
	}
	var activeWorkspaceRates int
	if err := db.Pool.QueryRow(t.Context(), `
		select count(*) from catalog_rates where workspace_id = $1 and level = 'workspace'
			and type = 'billable_rates' and (end_at is null or end_at > now())`,
		session.WorkspaceID).Scan(&activeWorkspaceRates); err != nil || activeWorkspaceRates != 0 {
		t.Fatalf("workspace rate remained active after disabling: %d, %v", activeWorkspaceRates, err)
	}

	// Verify issue #214 scenario: 100 EUR project member rate for 33m38s (2018s) => 5605 cents (56.05 EUR),
	// and legacy catalog_projects.rate (92 EUR, e.g. archive-imported without catalog_rates) => 9200 cents/h.
	issueDay := start.Add(24 * time.Hour)
	issueDate := issueDay.Format("2006-01-02")
	request(http.MethodPut, workspace, trackapi.WorkspacePayload{
		DefaultCurrency: lo.ToPtr("EUR"), DefaultHourlyRate: lo.ToPtr(float32(106)),
	}, http.StatusOK)
	request(http.MethodPut, memberIDPath, trackapi.UserPutPayload{
		Rate: lo.ToPtr(float32(100)), RateChangeMode: lo.ToPtr("override-all"),
	}, http.StatusOK)
	if _, err := db.Pool.Exec(t.Context(), `
		insert into tracking_time_entries (workspace_id, user_id, project_id, billable, start_time, stop_time, duration_seconds)
		values ($1, $2, $3, true, $4, $5, 2018)`,
		session.WorkspaceID, userID, newProjectID, issueDay, issueDay.Add(2018*time.Second),
	); err != nil {
		t.Fatal(err)
	}
	var importedProjectID int64
	if err := db.Pool.QueryRow(t.Context(), `
		insert into catalog_projects (workspace_id, name, active, billable, rate)
		values ($1, 'Imported Rated Project', true, true, 92)
		returning id`, session.WorkspaceID,
	).Scan(&importedProjectID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(t.Context(), `
		insert into tracking_time_entries (workspace_id, user_id, project_id, billable, start_time, stop_time, duration_seconds)
		values ($1, $2, $3, true, $4, $5, 3600)`,
		session.WorkspaceID, userID, importedProjectID, issueDay.Add(2*time.Hour), issueDay.Add(3*time.Hour),
	); err != nil {
		t.Fatal(err)
	}
	issueSummaryBody := request(http.MethodPost, reportPath+"/summary/time_entries",
		reportsapi.BasePost{StartDate: &issueDate, EndDate: &issueDate}, http.StatusOK)
	var issueSummary reportsapi.SavedSummaryReportData
	mustDecodeJSON(t, issueSummaryBody, &issueSummary)
	if issueSummary.Totals == nil || lo.FromPtr(issueSummary.Totals.BillableAmountInCents) != 5605+9200 {
		t.Fatalf("issue #214 summary total = %v, want %d: %s",
			issueSummary.Totals, 5605+9200, issueSummaryBody)
	}
}
