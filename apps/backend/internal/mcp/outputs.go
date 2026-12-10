package mcpserver

// Output types are lean projections of the Track v9 models: only the fields an
// agent needs. The generated publictrack models are far larger (every field a
// pointer, nested preferences and permissions), which would bloat each tool's
// outputSchema and result for no benefit.

type workspace struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	OrganizationID *int64 `json:"organization_id,omitempty"`
	Admin          *bool  `json:"admin,omitempty"`
	Premium        *bool  `json:"premium,omitempty"`
}

type project struct {
	ID          int64  `json:"id"`
	WorkspaceID int64  `json:"workspace_id"`
	ClientID    *int64 `json:"client_id"`
	Name        string `json:"name"`
	Active      bool   `json:"active"`
	Billable    *bool  `json:"billable,omitempty"`
	IsPrivate   *bool  `json:"is_private,omitempty"`
	Color       string `json:"color,omitempty"`
}

type client struct {
	ID          int64  `json:"id"`
	WorkspaceID int64  `json:"wid"`
	Name        string `json:"name"`
	Archived    bool   `json:"archived"`
}

type tag struct {
	ID          int64  `json:"id"`
	WorkspaceID int64  `json:"workspace_id"`
	Name        string `json:"name"`
}

type timeEntry struct {
	ID          int64    `json:"id"`
	WorkspaceID int64    `json:"workspace_id"`
	ProjectID   *int64   `json:"project_id"`
	Description *string  `json:"description"`
	Start       string   `json:"start"`
	Stop        *string  `json:"stop"`
	Duration    int64    `json:"duration" jsonschema:"seconds; negative while the timer is running"`
	Billable    bool     `json:"billable"`
	Tags        []string `json:"tags"`
}

type workspacesOutput struct {
	Workspaces []workspace `json:"workspaces"`
}

type projectsOutput struct {
	Projects []project `json:"projects"`
}

type clientsOutput struct {
	Clients []client `json:"clients"`
}

type tagsOutput struct {
	Tags []tag `json:"tags"`
}

type timeEntriesOutput struct {
	TimeEntries []timeEntry `json:"time_entries"`
}

type currentTimerOutput struct {
	TimeEntry *timeEntry `json:"time_entry" jsonschema:"the running time entry, or null when no timer is running"`
}

type deleteOutput struct {
	Deleted     bool  `json:"deleted"`
	WorkspaceID int64 `json:"workspace_id"`
	EntryID     int64 `json:"entry_id"`
}

// normalized makes list fields non-null so they always satisfy the output schema.
func (entry timeEntry) normalized() timeEntry {
	if entry.Tags == nil {
		entry.Tags = []string{}
	}
	return entry
}
