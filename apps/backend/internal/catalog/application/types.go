package application

import (
	"context"
	"time"
)

type ClientStatus string

const (
	ClientStatusBoth     ClientStatus = "both"
	ClientStatusActive   ClientStatus = "active"
	ClientStatusArchived ClientStatus = "archived"
)

type SortOrder string

const (
	SortOrderAscending  SortOrder = "ASC"
	SortOrderDescending SortOrder = "DESC"
)

type ProjectSortField string

const (
	ProjectSortFieldName      ProjectSortField = "name"
	ProjectSortFieldCreatedAt ProjectSortField = "created_at"
)

type TaskSortField string

const (
	TaskSortFieldName      TaskSortField = "name"
	TaskSortFieldCreatedAt TaskSortField = "created_at"
)

type ClientView struct {
	ID          int64
	WorkspaceID int64
	Name        string
	Notes       string
	Archived    bool
	CreatedBy   *int64
	CreatedAt   time.Time
}

type GroupView struct {
	ID             int64
	OrganizationID int64
	Name           string
	CreatedAt      time.Time
}

type GroupMemberView struct {
	GroupID  int64
	UserID   int64
	UserName string
}

type GroupWorkspaceView struct {
	GroupID     int64
	WorkspaceID int64
}

type TagView struct {
	ID          int64
	WorkspaceID int64
	Name        string
	DeletedAt   *time.Time
	CreatedBy   *int64
	CreatedAt   time.Time
}

type ProjectUserView struct {
	Rate                 *float64
	RateLastUpdated      *time.Time
	LaborCost            *float64
	LaborCostLastUpdated *time.Time
	ProjectID            int64
	UserID               int64
	Role                 string
	WorkspaceID          int64
	CreatedAt            time.Time
}

type ProjectGroupView struct {
	ID          int64
	WorkspaceID int64
	ProjectID   int64
	GroupID     int64
}

type CreateProjectUserCommand struct {
	Rates       []CreateRateCommand
	WorkspaceID int64
	ProjectID   int64
	UserID      int64
	Manager     bool
}

type CreateProjectGroupCommand struct {
	WorkspaceID int64
	ProjectID   int64
	GroupID     int64
}

type UpdateProjectUserCommand struct {
	Rates       []CreateRateCommand
	WorkspaceID int64
	ProjectID   int64
	UserID      int64
	Manager     *bool
}

type ProjectCountView struct {
	ProjectID int64
	Count     int
}

type RecurringPeriodView struct {
	StartDate time.Time
	EndDate   time.Time
}

type ProjectView struct {
	ID               int64
	WorkspaceID      int64
	ClientID         *int64
	Name             string
	Active           bool
	Pinned           bool
	Template         bool
	ActualSeconds    int64
	Recurring        bool
	PeriodStart      *time.Time
	PeriodEnd        *time.Time
	ClientName       *string
	CreatedAt        time.Time
	Color            string
	IsPrivate        bool
	Billable         bool
	StartDate        *time.Time
	EndDate          *time.Time
	EstimatedSeconds *int64
	FixedFee         *float64
	Currency         *string
	Rate             *float64
	RateLastUpdated  *time.Time
}

type TaskView struct {
	ID           int64
	WorkspaceID  int64
	ProjectID    *int64
	Name         string
	Active       bool
	ProjectName  *string
	ProjectColor *string
}

type TaskPage struct {
	Tasks      []TaskView
	Page       int
	PerPage    int
	TotalCount int
	SortField  TaskSortField
	SortOrder  SortOrder
}

type ListClientsFilter struct {
	Name   string
	Status ClientStatus
}

type ListTagsFilter struct {
	Search  string
	Page    int
	PerPage int
}

type ListProjectUsersFilter struct {
	VisibleToUserID *int64
	ProjectIDs      []int64
}

type ListProjectsFilter struct {
	Active          *bool
	ProjectID       *int64
	VisibleToUserID *int64
	OnlyTemplates   bool
	Name            string
	Search          string
	Page            int
	PerPage         int
	SortField       ProjectSortField
	SortOrder       SortOrder
	SortPinned      bool
}

type ListTasksFilter struct {
	Active          *bool
	IncludeAll      bool
	ProjectID       *int64
	VisibleToUserID *int64
	Search          string
	Page            int
	PerPage         int
	SortField       TaskSortField
	SortOrder       SortOrder
}

type CreateClientCommand struct {
	WorkspaceID int64
	CreatedBy   int64
	Name        string
	Notes       string
}

type CreateGroupCommand struct {
	OrganizationID int64
	CreatedBy      int64
	Name           string
}

type CreateTagCommand struct {
	WorkspaceID int64
	CreatedBy   int64
	Name        string
}

type CreateProjectCommand struct {
	Currency    *string
	RateChange  *CreateRateCommand
	WorkspaceID int64
	CreatedBy   int64
	ClientID    *int64
	Name        string
	Active      *bool
	Template    *bool
	Recurring   *bool
	Color       *string
	IsPrivate   *bool
	Billable    *bool
}

type CreateTaskCommand struct {
	WorkspaceID int64
	CreatedBy   int64
	ProjectID   *int64
	Name        string
	Active      *bool
}

type UpdateClientCommand struct {
	WorkspaceID int64
	ClientID    int64
	Name        *string
	Notes       *string
}

type RestoreClientCommand struct {
	WorkspaceID        int64
	ClientID           int64
	RestoreAllProjects bool
	ProjectIDs         []int64
}

type UpdateProjectCommand struct {
	ActorID        int64
	Currency       *string
	Rate           *float64
	RateChangeMode *RateChangeMode
	WorkspaceID    int64
	ProjectID      int64
	ClientID       *int64
	Name           *string
	Active         *bool
	Template       *bool
	Recurring      *bool
	Color          *string
	IsPrivate      *bool
	Billable       *bool
}

type SetProjectPinnedCommand struct {
	WorkspaceID int64
	ProjectID   int64
	Pinned      bool
}

type UpdateTagCommand struct {
	WorkspaceID int64
	TagID       int64
	Name        *string
}

type UpdateTaskCommand struct {
	WorkspaceID int64
	ProjectID   int64
	TaskID      int64
	Name        *string
	Active      *bool
}

type PatchProjectCommand struct {
	WorkspaceID int64
	ProjectID   int64
	Name        *string
	ClientID    *int64
	Active      *bool
	Template    *bool
	Recurring   *bool
	Color       *string
	IsPrivate   *bool
	Billable    *bool
}

type PatchTaskCommand struct {
	WorkspaceID int64
	ProjectID   int64
	TaskID      int64
	Name        *string
	Active      *bool
}

type PatchProjectUserCommand struct {
	WorkspaceID int64
	ProjectID   int64
	UserID      int64
	Role        string
}

type Store interface {
	ListClients(context.Context, int64, ListClientsFilter) ([]ClientView, error)
	ListClientsByIDs(context.Context, int64, []int64) ([]ClientView, error)
	GetClient(context.Context, int64, int64) (ClientView, bool, error)
	CreateClient(context.Context, CreateClientCommand) (ClientView, error)
	UpdateClient(context.Context, ClientView) error
	DeleteClients(context.Context, int64, []int64) error
	ArchiveClientAndProjects(context.Context, int64, int64) ([]int64, error)
	RestoreClientAndProjects(context.Context, int64, int64, []int64, bool) error
	ListGroups(ctx context.Context, organizationID int64) ([]GroupView, error)
	GetGroup(ctx context.Context, organizationID int64, groupID int64) (GroupView, bool, error)
	GetGroupByID(ctx context.Context, groupID int64) (GroupView, bool, error)
	CreateGroup(context.Context, CreateGroupCommand) (GroupView, error)
	UpdateGroup(context.Context, GroupView) error
	DeleteGroup(ctx context.Context, organizationID int64, groupID int64) error
	ListGroupMembers(ctx context.Context, groupID int64) ([]GroupMemberView, error)
	AddGroupMember(ctx context.Context, groupID int64, userID int64) error
	RemoveGroupMember(ctx context.Context, groupID int64, userID int64) error
	ListGroupWorkspaces(ctx context.Context, groupID int64) ([]GroupWorkspaceView, error)
	AddGroupWorkspace(ctx context.Context, groupID int64, workspaceID int64) error
	RemoveGroupWorkspace(ctx context.Context, groupID int64, workspaceID int64) error
	ListTags(context.Context, int64, ListTagsFilter) ([]TagView, error)
	GetTag(context.Context, int64, int64) (TagView, bool, error)
	CreateTag(context.Context, CreateTagCommand) (TagView, error)
	EnsureTagsByName(context.Context, int64, int64, []string) ([]int64, error)
	UpdateTag(context.Context, TagView) error
	DeleteTag(context.Context, int64, int64) error
	DeleteTags(context.Context, int64, []int64) error
	ListProjectUsers(context.Context, int64, ListProjectUsersFilter) ([]ProjectUserView, error)
	GetProjectUser(context.Context, int64, int64, int64) (ProjectUserView, bool, error)
	CreateProjectUser(context.Context, CreateProjectUserCommand) (ProjectUserView, error)
	UpdateProjectUser(context.Context, ProjectUserView, *string, []CreateRateCommand) error
	DeleteProjectUser(context.Context, int64, int64, int64) error
	ListProjectGroups(context.Context, int64, []int64) ([]ProjectGroupView, error)
	GetProjectGroup(context.Context, int64, int64) (ProjectGroupView, bool, error)
	CreateProjectGroup(context.Context, CreateProjectGroupCommand) (ProjectGroupView, error)
	DeleteProjectGroup(context.Context, int64, int64) error
	ListProjects(context.Context, int64, ListProjectsFilter) ([]ProjectView, error)
	GetProject(context.Context, int64, int64) (ProjectView, bool, error)
	CreateProject(context.Context, CreateProjectCommand) (ProjectView, error)
	UpdateProject(context.Context, ProjectView, *string, *CreateRateCommand) error
	DeleteProject(context.Context, int64, int64) error
	ReassignProjectTimeEntries(ctx context.Context, workspaceID int64, fromProjectID int64, toProjectID int64) (int64, error)
	DeleteProjectTasks(ctx context.Context, workspaceID int64, projectID int64) (int64, error)
	UnassignProjectTimeEntries(ctx context.Context, workspaceID int64, projectID int64) (int64, error)
	CountProjectTasks(context.Context, int64, []int64) ([]ProjectCountView, error)
	CountProjectUsers(context.Context, int64, []int64) ([]ProjectCountView, error)
	ExistingProjectIDs(context.Context, int64, []int64) ([]int64, error)
	SetProjectPinned(context.Context, int64, int64, bool) error
	ListTasks(context.Context, int64, ListTasksFilter) (TaskPage, error)
	GetTask(context.Context, int64, int64) (TaskView, bool, error)
	GetTaskByWorkspace(context.Context, int64, int64) (TaskView, bool, error)
	CreateTask(context.Context, CreateTaskCommand) (TaskView, error)
	UpdateTask(context.Context, TaskView) error
	DeleteTask(context.Context, int64, int64) error
	GetWorkspaceMemberByID(context.Context, int64, int64) (bool, error)
	CreateRate(context.Context, CreateRateCommand) (RateView, error)
	ListRatesByLevel(context.Context, int64, RateLevel, int64, RateType) ([]RateView, error)
	PatchProjects(context.Context, int64, []int64, []PatchProjectCommand) error
	PatchTasks(context.Context, int64, int64, []int64, []PatchTaskCommand) error
	PatchProjectUsers(context.Context, int64, [][2]int64, []PatchProjectUserCommand) error
}
