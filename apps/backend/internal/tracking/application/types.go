package application

import (
	"context"
	"errors"
	"time"

	catalogapplication "opentoggl/backend/apps/backend/internal/catalog/application"
)

var (
	ErrStoreRequired          = errors.New("tracking store is required")
	ErrCatalogQueriesRequired = errors.New("tracking catalog queries are required")
	ErrInvalidWorkspace       = errors.New("tracking workspace id must be positive")
	ErrProjectAccess          = errors.New("project access required")
	ErrTimeEntryNotFound      = errors.New("tracking time entry not found")
	ErrRunningTimeEntryExists = errors.New("tracking running time entry already exists")
	ErrFavoriteNotFound       = errors.New("tracking favorite not found")
	ErrGoalNotFound           = errors.New("tracking goal not found")
	ErrReminderNotFound       = errors.New("tracking reminder not found")
	ErrExpenseNotFound        = errors.New("tracking expense not found")
	ErrInvalidTimeRange       = errors.New("tracking time entry values are inconsistent")
	ErrReportLocked           = errors.New("tracking time entry is locked by report_locked_at")
	ErrRequiredFieldMissing   = errors.New("tracking time entry missing required field")
)

type TimeEntryView struct {
	ID            int64
	WorkspaceID   int64
	UserID        int64
	ClientID      *int64
	ProjectID     *int64
	TaskID        *int64
	Description   string
	Billable      bool
	Start         time.Time
	Stop          *time.Time
	Duration      int
	CreatedWith   string
	TagIDs        []int64
	TagNames      []string
	ExpenseIDs    []int64
	DeletedAt     *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
	ClientName    *string
	ProjectName   *string
	TaskName      *string
	ProjectActive *bool
	ProjectColor  *string
}

type ProjectStatisticsView struct {
	EarliestTimeEntry *time.Time
	LatestTimeEntry   *time.Time
}

type DashboardActivityView struct {
	ID          int64
	UserID      int64
	ProjectID   *int64
	Description string
	Duration    int
	Stop        *time.Time
}

type MostActiveUserView struct {
	UserID   int64
	Duration int
}

type ListTimeEntriesFilter struct {
	UserID      int64
	WorkspaceID int64
	// WorkspaceIDs restricts the read to a set of workspaces. It is what the
	// account-wide /me/time_entries routes use, so they stay correct when the
	// user's home workspace and default workspace disagree. Ignored when
	// WorkspaceID is set.
	WorkspaceIDs []int64
	Since        *time.Time
	Before       *time.Time
	StartDate    *time.Time
	EndDate      *time.Time
	IncludeAll   bool
}

type CreateTimeEntryCommand struct {
	WorkspaceID int64
	UserID      int64
	Billable    bool
	Description string
	Start       time.Time
	Stop        *time.Time
	Duration    *int
	CreatedWith string
	ProjectID   *int64
	TaskID      *int64
	TagIDs      []int64
}

type UpdateTimeEntryCommand struct {
	WorkspaceID int64
	TimeEntryID int64
	UserID      int64
	Billable    *bool
	Description *string
	Start       *time.Time
	Stop        *time.Time
	Duration    *int
	ProjectID   *int64
	TaskID      *int64
	TagIDs      []int64
	ReplaceTags bool
	// AddTagIDs and RemoveTagIDs express the incremental tag semantics Toggl's
	// bulk patch uses for the `add` and `remove` ops on /tags: the entry keeps
	// the tags it already has, minus/plus these. They are applied after
	// ReplaceTags so a replace followed by an add still behaves sanely.
	AddTagIDs    []int64
	RemoveTagIDs []int64
}

type PatchTimeEntriesCommand struct {
	WorkspaceID  int64
	UserID       int64
	TimeEntryIDs []int64
	Billable     *bool
	Description  *string
	Start        *time.Time
	Stop         *time.Time
	Duration     *int
	ProjectID    *int64
	TaskID       *int64
	TagIDs       []int64
	ReplaceTags  bool
	AddTagIDs    []int64
	RemoveTagIDs []int64
}

// PatchTimeEntryFailure reports one entry the bulk patch could not apply.
// Toggl's contract for this endpoint is explicitly non-transactional ("patch
// will be executed partially when there are errors with some records, no
// transaction, no rollback"), so a failing entry must not abort the ones that
// still succeed — it is reported here instead.
type PatchTimeEntryFailure struct {
	ID      int64
	Message string
}

type FavoriteView struct {
	ID          int64
	WorkspaceID int64
	UserID      int64
	ProjectID   *int64
	TaskID      *int64
	Description string
	Billable    bool
	Public      bool
	Rank        int
	TagIDs      []int64
	DeletedAt   *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type UpsertFavoriteCommand struct {
	WorkspaceID int64
	UserID      int64
	FavoriteID  *int64
	ProjectID   *int64
	TaskID      *int64
	Description *string
	Billable    *bool
	Public      *bool
	Rank        *int
	TagIDs      []int64
	ReplaceTags bool
}

type GoalView struct {
	ID            int64
	WorkspaceID   int64
	UserID        int64
	CreatorUserID int64
	Name          string
	Active        bool
	Billable      bool
	Comparison    string
	Recurrence    string
	Icon          string
	TargetSeconds int
	StartDate     time.Time
	EndDate       *time.Time
	ProjectIDs    []int64
	TaskIDs       []int64
	TagIDs        []int64
	DeletedAt     *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time

	// CurrentRecurrenceTrackedSeconds is the sum of time entry durations (in seconds)
	// within the current recurrence window, filtered by the goal's project/tag/task IDs.
	// Populated by the service layer, not stored in the database.
	CurrentRecurrenceTrackedSeconds int
}

type CreateGoalCommand struct {
	WorkspaceID   int64
	UserID        int64
	CreatorUserID int64
	Name          string
	Billable      bool
	Comparison    string
	Recurrence    string
	Icon          string
	TargetSeconds int
	StartDate     time.Time
	EndDate       *time.Time
	ProjectIDs    []int64
	TaskIDs       []int64
	TagIDs        []int64
}

type UpdateGoalCommand struct {
	WorkspaceID   int64
	GoalID        int64
	UserID        int64
	Active        *bool
	Name          *string
	Comparison    *string
	Icon          *string
	TargetSeconds *int
	EndDate       *time.Time
}

type ListGoalsFilter struct {
	UserID   int64
	Active   *bool
	Page     int
	PerPage  int
	TeamGoal bool
}

type ReminderView struct {
	ID                   int64
	WorkspaceID          int64
	Frequency            int
	ThresholdHours       float64
	EmailReminderEnabled bool
	SlackReminderEnabled bool
	UserIDs              []int64
	GroupIDs             []int64
	DeletedAt            *time.Time
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

type UpsertReminderCommand struct {
	WorkspaceID          int64
	ReminderID           *int64
	Frequency            int
	ThresholdHours       float64
	EmailReminderEnabled bool
	SlackReminderEnabled bool
	UserIDs              []int64
	GroupIDs             []int64
}

type ExpenseView struct {
	ID            int64
	WorkspaceID   int64
	UserID        int64
	TimeEntryID   *int64
	Description   string
	Category      string
	State         string
	Currency      string
	TotalAmount   int
	DateOfExpense time.Time
	DeletedAt     *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type CreateExpenseCommand struct {
	WorkspaceID   int64
	UserID        int64
	TimeEntryID   *int64
	Description   string
	Category      string
	State         string
	Currency      string
	TotalAmount   int
	DateOfExpense time.Time
}

type TimelineEventView struct {
	ID        int64
	UserID    int64
	DesktopID string
	Filename  string
	Title     string
	StartTime int
	EndTime   int
	Idle      bool
}

type TimeEntrySearchView struct {
	ID           int64
	WorkspaceID  int64
	Description  string
	ProjectID    *int64
	ProjectName  *string
	TaskID       *int64
	TaskName     *string
	ProjectColor *string
	TagIDs       []int64
	TagNames     []string
	Billable     bool
	Start        time.Time
	Stop         *time.Time
	Duration     int
}

type Store interface {
	CreateTimeEntry(context.Context, CreateTimeEntryRecord) (TimeEntryView, error)
	GetTimeEntry(context.Context, int64, int64, int64) (TimeEntryView, bool, error)
	GetTimeEntryForUser(context.Context, int64, int64) (TimeEntryView, bool, error)
	ListTimeEntries(context.Context, int64, ListTimeEntriesFilter) ([]TimeEntryView, error)
	ListTimeEntriesForUser(context.Context, ListTimeEntriesFilter) ([]TimeEntryView, error)
	SearchTimeEntries(context.Context, int64, int64, string) ([]TimeEntrySearchView, error)
	ListRecentTimeEntrySuggestions(context.Context, int64, int64, int) ([]TimeEntrySearchView, error)
	ListWorkspaceTimeEntries(context.Context, int64, *time.Time, *time.Time) ([]TimeEntryView, error)
	GetCurrentTimeEntry(context.Context, int64) (TimeEntryView, bool, error)
	UpdateTimeEntry(context.Context, UpdateTimeEntryRecord) (TimeEntryView, error)
	DeleteTimeEntry(context.Context, int64, int64, int64) error
	SetRunningTimeEntry(context.Context, int64, int64) error
	ClearRunningTimeEntry(context.Context, int64) error

	ListFavorites(context.Context, int64, int64) ([]FavoriteView, error)
	CreateFavorite(context.Context, CreateFavoriteRecord) (FavoriteView, error)
	UpdateFavorite(context.Context, UpdateFavoriteRecord) (FavoriteView, error)
	DeleteFavorite(context.Context, int64, int64, int64) error

	ListGoals(context.Context, int64, ListGoalsFilter) ([]GoalView, error)
	GetGoal(context.Context, int64, int64, int64) (GoalView, bool, error)
	CreateGoal(context.Context, CreateGoalRecord) (GoalView, error)
	UpdateGoal(context.Context, UpdateGoalRecord) (GoalView, error)
	DeleteGoal(context.Context, int64, int64, int64) error
	SumGoalTrackedSeconds(context.Context, SumGoalTrackedSecondsQuery) (int, error)

	ListReminders(context.Context, int64) ([]ReminderView, error)
	GetReminder(context.Context, int64, int64) (ReminderView, bool, error)
	CreateReminder(context.Context, CreateReminderRecord) (ReminderView, error)
	UpdateReminder(context.Context, UpdateReminderRecord) (ReminderView, error)
	DeleteReminder(context.Context, int64, int64) error

	ListExpenses(context.Context, int64, int64) ([]ExpenseView, error)
	CreateExpense(context.Context, CreateExpenseRecord) (ExpenseView, error)

	ListTimelineEvents(context.Context, int64, int, int) ([]TimelineEventView, error)
	ReplaceTimelineEvents(context.Context, int64, []TimelineEventView) error
	DeleteTimelineEvents(context.Context, int64) error
	GetProjectStatistics(context.Context, int64, int64) (ProjectStatisticsView, error)
}

type CatalogQueries interface {
	IsWorkspaceAdmin(context.Context, int64, int64) (bool, error)
	ListProjects(context.Context, int64, catalogapplication.ListProjectsFilter) ([]catalogapplication.ProjectView, error)
	GetProject(context.Context, int64, int64) (catalogapplication.ProjectView, error)
	GetTask(context.Context, int64, int64, int64) (catalogapplication.TaskView, error)
}

type CreateTimeEntryRecord struct {
	WorkspaceID int64
	UserID      int64
	ClientID    *int64
	ProjectID   *int64
	TaskID      *int64
	Description string
	Billable    bool
	Start       time.Time
	Stop        *time.Time
	Duration    int
	CreatedWith string
	TagIDs      []int64
	ExpenseIDs  []int64
}

// UpdateTimeEntryRecord is an alias for TimeEntryView — the store writes all view fields back.
type UpdateTimeEntryRecord = TimeEntryView

type CreateFavoriteRecord struct {
	WorkspaceID int64
	UserID      int64
	ProjectID   *int64
	TaskID      *int64
	Description string
	Billable    bool
	Public      bool
	Rank        int
	TagIDs      []int64
}

// UpdateFavoriteRecord is an alias for FavoriteView — the store writes all view fields back.
type UpdateFavoriteRecord = FavoriteView

type CreateGoalRecord struct {
	WorkspaceID   int64
	UserID        int64
	CreatorUserID int64
	Name          string
	Active        bool
	Billable      bool
	Comparison    string
	Recurrence    string
	Icon          string
	TargetSeconds int
	StartDate     time.Time
	EndDate       *time.Time
	ProjectIDs    []int64
	TaskIDs       []int64
	TagIDs        []int64
}

// UpdateGoalRecord is an alias for GoalView — the store writes all view fields back.
type UpdateGoalRecord = GoalView

type CreateReminderRecord struct {
	WorkspaceID          int64
	Frequency            int
	ThresholdHours       float64
	EmailReminderEnabled bool
	SlackReminderEnabled bool
	UserIDs              []int64
	GroupIDs             []int64
}

// UpdateReminderRecord is an alias for ReminderView — the store writes all view fields back.
type UpdateReminderRecord = ReminderView

type SumGoalTrackedSecondsQuery struct {
	WorkspaceID int64
	UserID      int64
	StartDate   time.Time
	EndDate     time.Time
	ProjectIDs  []int64
	TaskIDs     []int64
	TagIDs      []int64
}

type CreateExpenseRecord struct {
	WorkspaceID   int64
	UserID        int64
	TimeEntryID   *int64
	Description   string
	Category      string
	State         string
	Currency      string
	TotalAmount   int
	DateOfExpense time.Time
}
