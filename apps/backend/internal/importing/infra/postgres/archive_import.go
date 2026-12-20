package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	catalogapplication "opentoggl/backend/apps/backend/internal/catalog/application"
	importingapplication "opentoggl/backend/apps/backend/internal/importing/application"

	"github.com/jackc/pgx/v5"
)

type importedIDBindings struct {
	bySource map[int64]int64
}

func (bindings *importedIDBindings) Add(sourceID int64, targetID int64) {
	if sourceID <= 0 || targetID <= 0 {
		return
	}
	if bindings.bySource == nil {
		bindings.bySource = make(map[int64]int64)
	}
	bindings.bySource[sourceID] = targetID
}

func (bindings importedIDBindings) Resolve(sourceID int64) (int64, bool) {
	if sourceID <= 0 {
		return 0, false
	}
	targetID, ok := bindings.bySource[sourceID]
	return targetID, ok
}

type archiveImporter struct {
	archive          importingapplication.ImportedArchive
	clientIDs        importedIDBindings
	writtenClientIDs []int64
	projectIDs       importedIDBindings
	requestedBy      int64
	tx               pgx.Tx
	userIDs          importedIDBindings
	workspaceID      int64
}

func (store *Store) ImportWorkspaceArchive(
	ctx context.Context,
	command importingapplication.ImportWorkspaceArchiveCommand,
) error {
	tx, err := store.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin import transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	importer := archiveImporter{
		archive:     command.Archive,
		requestedBy: command.RequestedBy,
		tx:          tx,
		workspaceID: command.WorkspaceID,
	}
	if err := importer.importWorkspaceUsers(ctx); err != nil {
		return err
	}
	if err := importer.importClients(ctx); err != nil {
		return err
	}
	if err := importer.importTags(ctx); err != nil {
		return err
	}
	if err := importer.importProjects(ctx); err != nil {
		return err
	}
	if err := importer.importProjectUsers(ctx); err != nil {
		return err
	}
	if err := importer.syncSequences(ctx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit import transaction: %w", err)
	}
	if store.afterArchiveClientsCommitted != nil {
		store.afterArchiveClientsCommitted(ctx, command.WorkspaceID, importer.writtenClientIDs)
	}
	return nil
}

func (importer *archiveImporter) importClients(ctx context.Context) error {
	for _, client := range importer.archive.Clients.Items {
		clientID, err := importer.ensureClient(ctx, client)
		if err != nil {
			return err
		}
		importer.clientIDs.Add(client.ID, clientID)
		importer.writtenClientIDs = append(importer.writtenClientIDs, clientID)
	}
	return nil
}

func (importer *archiveImporter) importTags(ctx context.Context) error {
	for _, tag := range importer.archive.Tags.Items {
		if err := importer.ensureTag(ctx, tag); err != nil {
			return err
		}
	}
	return nil
}

func (importer *archiveImporter) importProjects(ctx context.Context) error {
	for _, project := range importer.archive.Projects.Items {
		projectID, err := importer.ensureProject(ctx, project)
		if err != nil {
			return err
		}
		importer.projectIDs.Add(project.ID, projectID)
	}
	return nil
}

func (importer *archiveImporter) importProjectUsers(ctx context.Context) error {
	for _, projectUser := range importer.archive.ProjectUsers.Items {
		projectID, ok := importer.projectIDs.Resolve(projectUser.ProjectID)
		if !ok {
			continue
		}
		userID, ok := importer.userIDs.Resolve(projectUser.UserID)
		if !ok {
			continue
		}

		role := "member"
		if projectUser.Manager {
			role = "admin"
		}
		if _, err := importer.tx.Exec(ctx, `
			insert into catalog_project_users (project_id, user_id, role)
			values ($1, $2, $3)
			on conflict (project_id, user_id) do update
			set role = excluded.role
		`, projectID, userID, role); err != nil {
			return fmt.Errorf("import project user project=%d user=%d: %w", projectUser.ProjectID, projectUser.UserID, err)
		}
		if err := importer.upsertProjectUserRate(ctx, projectID, userID, catalogapplication.RateTypeBillable, projectUser.Rate); err != nil {
			return fmt.Errorf("import project user rate project=%d user=%d: %w", projectUser.ProjectID, projectUser.UserID, err)
		}
		if err := importer.upsertProjectUserRate(ctx, projectID, userID, catalogapplication.RateTypeLaborCost, projectUser.LaborCost); err != nil {
			return fmt.Errorf("import project user labor cost project=%d user=%d: %w", projectUser.ProjectID, projectUser.UserID, err)
		}
	}
	return nil
}

func (importer *archiveImporter) upsertProjectUserRate(
	ctx context.Context,
	projectID int64,
	userID int64,
	rateType catalogapplication.RateType,
	amount *float64,
) error {
	if amount == nil || *amount <= 0 {
		return nil
	}
	levelID := catalogapplication.EncodeProjectUserID(projectID, userID)
	var current float64
	err := importer.tx.QueryRow(ctx, `
		select amount
		from catalog_rates
		where workspace_id = $1 and level = 'project_user' and level_id = $2
			and type = $3 and end_at is null
		order by start_at desc, id desc
		limit 1
	`, importer.workspaceID, levelID, rateType).Scan(&current)
	if err == nil && current == *amount {
		return nil
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("lookup %s: %w", rateType, err)
	}
	if _, err := importer.tx.Exec(ctx, `
		update catalog_rates
		set end_at = now(), updated_at = now()
		where workspace_id = $1 and level = 'project_user' and level_id = $2
			and type = $3 and end_at is null
	`, importer.workspaceID, levelID, rateType); err != nil {
		return fmt.Errorf("close %s: %w", rateType, err)
	}
	if _, err := importer.tx.Exec(ctx, `
		insert into catalog_rates (
			workspace_id, type, level, level_id, amount,
			start_at, end_at, rate_change_mode, project_user_id
		)
		values ($1, $2, 'project_user', $3, $4, now(), null, 'override-all', $3)
	`, importer.workspaceID, rateType, levelID, *amount); err != nil {
		return fmt.Errorf("insert %s: %w", rateType, err)
	}
	return nil
}

func (importer *archiveImporter) ensureClient(
	ctx context.Context,
	client importingapplication.ImportedClient,
) (int64, error) {
	createdBy := importer.createdByPointer(client.CreatorID)
	if existingID, found, err := importer.findScopedObjectByID(ctx, "catalog_clients", client.ID); err != nil {
		return 0, err
	} else if found {
		if _, err := importer.tx.Exec(ctx, `
			update catalog_clients
			set name = $3,
				archived = $4,
				created_by = $5
			where workspace_id = $1 and id = $2
		`, importer.workspaceID, existingID, strings.TrimSpace(client.Name), client.Archived, createdBy); err != nil {
			return 0, fmt.Errorf("update client %d: %w", existingID, err)
		}
		return existingID, nil
	}
	if existingID, found, err := importer.findScopedObjectByName(ctx, "catalog_clients", client.Name); err != nil {
		return 0, err
	} else if found {
		if _, err := importer.tx.Exec(ctx, `
			update catalog_clients
			set archived = $3,
				created_by = $4
			where workspace_id = $1 and id = $2
		`, importer.workspaceID, existingID, client.Archived, createdBy); err != nil {
			return 0, fmt.Errorf("update client %d by name: %w", existingID, err)
		}
		return existingID, nil
	}
	return importer.insertScopedClient(ctx, client, createdBy)
}

func (importer *archiveImporter) ensureTag(ctx context.Context, tag importingapplication.ImportedTag) error {
	createdBy := importer.createdByPointer(tag.CreatorID)
	if existingID, found, err := importer.findScopedObjectByID(ctx, "catalog_tags", tag.ID); err != nil {
		return err
	} else if found {
		_, err := importer.tx.Exec(ctx, `
			update catalog_tags
			set name = $3,
				deleted_at = null,
				created_by = $4
			where workspace_id = $1 and id = $2
		`, importer.workspaceID, existingID, strings.TrimSpace(tag.Name), createdBy)
		if err != nil {
			return fmt.Errorf("update tag %d: %w", existingID, err)
		}
		return nil
	}
	if existingID, found, err := importer.findScopedObjectByName(ctx, "catalog_tags", tag.Name); err != nil {
		return err
	} else if found {
		_, err := importer.tx.Exec(ctx, `
			update catalog_tags
			set deleted_at = null,
				created_by = $3
			where workspace_id = $1 and id = $2
		`, importer.workspaceID, existingID, createdBy)
		if err != nil {
			return fmt.Errorf("update tag %d by name: %w", existingID, err)
		}
		return nil
	}
	return importer.insertScopedTag(ctx, tag, createdBy)
}

func (importer *archiveImporter) ensureProject(
	ctx context.Context,
	project importingapplication.ImportedProject,
) (int64, error) {
	createdBy := importer.createdByPointer(0)
	clientID := importer.resolveImportedClientID(project)
	color := importedProjectColor(project)
	startDate := importedDatePointer(project.StartDate)
	if existingID, found, err := importer.findScopedObjectByID(ctx, "catalog_projects", project.ID); err != nil {
		return 0, err
	} else if found {
		if _, err := importer.tx.Exec(ctx, `
			update catalog_projects
			set client_id = $3, name = $4, active = $5, pinned = $6,
				created_by = $7, color = $8, billable = $9, is_private = $10, template = $11,
				recurring = $12, start_date = $13, estimated_seconds = $14, fixed_fee = $15,
				currency = $16, rate = $17
			where workspace_id = $1 and id = $2
		`, importer.workspaceID, existingID, clientID, strings.TrimSpace(project.Name), project.Active,
			project.Pinned, createdBy, color, project.Billable, project.IsPrivate,
			project.Template, project.Recurring, startDate, project.EstimatedSeconds, project.FixedFee,
			project.Currency, project.Rate); err != nil {
			return 0, fmt.Errorf("update project %d: %w", existingID, err)
		}
		return existingID, nil
	}
	if existingID, found, err := importer.findClientProjectByName(ctx, clientID, project.Name); err != nil {
		return 0, err
	} else if found {
		if _, err := importer.tx.Exec(ctx, `
			update catalog_projects
			set active = $3, pinned = $4, created_by = $5,
				color = $6, billable = $7, is_private = $8, template = $9, recurring = $10,
				start_date = $11, estimated_seconds = $12, fixed_fee = $13, currency = $14, rate = $15
			where workspace_id = $1 and id = $2
		`, importer.workspaceID, existingID, project.Active, project.Pinned,
			createdBy, color, project.Billable, project.IsPrivate, project.Template, project.Recurring,
			startDate, project.EstimatedSeconds, project.FixedFee, project.Currency, project.Rate); err != nil {
			return 0, fmt.Errorf("update project %d by name: %w", existingID, err)
		}
		return existingID, nil
	}
	return importer.insertScopedProject(ctx, project, clientID, createdBy, color, startDate)
}

func (importer *archiveImporter) insertScopedClient(
	ctx context.Context,
	client importingapplication.ImportedClient,
	createdBy *int64,
) (int64, error) {
	insertedID, inserted, err := importer.insertClientWithID(ctx, client.ID, client.Name, client.Archived, createdBy)
	if err != nil {
		return 0, err
	}
	if inserted {
		return insertedID, nil
	}

	err = importer.tx.QueryRow(ctx, `
		insert into catalog_clients (workspace_id, name, archived, created_by)
		values ($1, $2, $3, $4)
		returning id
	`, importer.workspaceID, strings.TrimSpace(client.Name), client.Archived, createdBy).Scan(&insertedID)
	if err != nil {
		return 0, fmt.Errorf("insert client %q: %w", client.Name, err)
	}
	return insertedID, nil
}

func (importer *archiveImporter) insertClientWithID(
	ctx context.Context,
	clientID int64,
	name string,
	archived bool,
	createdBy *int64,
) (int64, bool, error) {
	var insertedID int64
	err := importer.tx.QueryRow(ctx, `
		insert into catalog_clients (id, workspace_id, name, archived, created_by)
		values ($1, $2, $3, $4, $5)
		on conflict do nothing
		returning id
	`, clientID, importer.workspaceID, strings.TrimSpace(name), archived, createdBy).Scan(&insertedID)
	if err == nil {
		return insertedID, true, nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return 0, false, fmt.Errorf("insert client %d: %w", clientID, err)
}

func (importer *archiveImporter) insertScopedTag(
	ctx context.Context,
	tag importingapplication.ImportedTag,
	createdBy *int64,
) error {
	inserted, err := importer.insertTagWithID(ctx, tag.ID, tag.Name, createdBy)
	if err != nil {
		return err
	}
	if inserted {
		return nil
	}
	if _, err := importer.tx.Exec(ctx, `
		insert into catalog_tags (workspace_id, name, created_by)
		values ($1, $2, $3)
	`, importer.workspaceID, strings.TrimSpace(tag.Name), createdBy); err != nil {
		return fmt.Errorf("insert tag %q: %w", tag.Name, err)
	}
	return nil
}

func (importer *archiveImporter) insertTagWithID(
	ctx context.Context,
	tagID int64,
	name string,
	createdBy *int64,
) (bool, error) {
	tag, err := importer.tx.Exec(ctx, `
		insert into catalog_tags (id, workspace_id, name, created_by)
		values ($1, $2, $3, $4)
		on conflict do nothing
	`, tagID, importer.workspaceID, strings.TrimSpace(name), createdBy)
	if err != nil {
		return false, fmt.Errorf("insert tag %d: %w", tagID, err)
	}
	return tag.RowsAffected() > 0, nil
}

func (importer *archiveImporter) insertScopedProject(
	ctx context.Context,
	project importingapplication.ImportedProject,
	clientID *int64,
	createdBy *int64,
	color string,
	startDate *time.Time,
) (int64, error) {
	insertedID, inserted, err := importer.insertProjectWithID(ctx, project, clientID, createdBy, color, startDate)
	if err != nil {
		return 0, err
	}
	if inserted {
		return insertedID, nil
	}

	err = importer.tx.QueryRow(ctx, `
		insert into catalog_projects (
			workspace_id, client_id, name, active, pinned, created_by,
			color, billable, is_private, template, recurring,
			start_date, estimated_seconds, fixed_fee, currency, rate
		) values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
		returning id
	`, importer.workspaceID, clientID, strings.TrimSpace(project.Name), project.Active, project.Pinned,
		createdBy, color, project.Billable, project.IsPrivate, project.Template,
		project.Recurring, startDate, project.EstimatedSeconds, project.FixedFee, project.Currency,
		project.Rate).Scan(&insertedID)
	if err != nil {
		return 0, fmt.Errorf("insert project %q: %w", project.Name, err)
	}
	return insertedID, nil
}

func (importer *archiveImporter) insertProjectWithID(
	ctx context.Context,
	project importingapplication.ImportedProject,
	clientID *int64,
	createdBy *int64,
	color string,
	startDate *time.Time,
) (int64, bool, error) {
	var insertedID int64
	err := importer.tx.QueryRow(ctx, `
		insert into catalog_projects (
			id, workspace_id, client_id, name, active, pinned, created_by,
			color, billable, is_private, template, recurring,
			start_date, estimated_seconds, fixed_fee, currency, rate
		) values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)
		on conflict do nothing
		returning id
	`, project.ID, importer.workspaceID, clientID, strings.TrimSpace(project.Name), project.Active,
		project.Pinned, createdBy, color, project.Billable, project.IsPrivate,
		project.Template, project.Recurring, startDate, project.EstimatedSeconds, project.FixedFee,
		project.Currency, project.Rate).Scan(&insertedID)
	if err == nil {
		return insertedID, true, nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return 0, false, fmt.Errorf("insert project %d: %w", project.ID, err)
}

func importedProjectColor(project importingapplication.ImportedProject) string {
	if project.Color != nil && strings.HasPrefix(*project.Color, "#") {
		return *project.Color
	}
	return "#0b83d9"
}

func importedDatePointer(value *string) *time.Time {
	if value == nil || *value == "" {
		return nil
	}
	parsed, err := time.Parse("2006-01-02", *value)
	if err != nil {
		return nil
	}
	return &parsed
}

func (importer *archiveImporter) createdByPointer(sourceUserID int64) *int64 {
	if userID, ok := importer.userIDs.Resolve(sourceUserID); ok {
		return &userID
	}
	if importer.requestedBy <= 0 {
		return nil
	}
	return &importer.requestedBy
}

func (importer *archiveImporter) resolveImportedClientID(project importingapplication.ImportedProject) *int64 {
	if project.ClientID != nil {
		if clientID, ok := importer.clientIDs.Resolve(*project.ClientID); ok {
			return &clientID
		}
	}
	if project.CID != nil {
		if clientID, ok := importer.clientIDs.Resolve(*project.CID); ok {
			return &clientID
		}
	}
	return nil
}

func (importer *archiveImporter) findScopedObjectByID(
	ctx context.Context,
	table string,
	objectID int64,
) (int64, bool, error) {
	var existingID int64
	err := importer.tx.QueryRow(ctx, fmt.Sprintf(`
		select id
		from %s
		where workspace_id = $1 and id = $2
	`, table), importer.workspaceID, objectID).Scan(&existingID)
	switch {
	case err == nil:
		return existingID, true, nil
	case errors.Is(err, pgx.ErrNoRows):
		return 0, false, nil
	default:
		return 0, false, fmt.Errorf("lookup %s id %d: %w", table, objectID, err)
	}
}

func (importer *archiveImporter) findScopedObjectByName(
	ctx context.Context,
	table string,
	name string,
) (int64, bool, error) {
	var existingID int64
	err := importer.tx.QueryRow(ctx, fmt.Sprintf(`
		select id
		from %s
		where workspace_id = $1 and lower(name) = lower($2)
	`, table), importer.workspaceID, strings.TrimSpace(name)).Scan(&existingID)
	switch {
	case err == nil:
		return existingID, true, nil
	case errors.Is(err, pgx.ErrNoRows):
		return 0, false, nil
	default:
		return 0, false, fmt.Errorf("lookup %s name %q: %w", table, name, err)
	}
}

// findClientProjectByName matches a project by name within its client:
// project names are unique per client, so "General" of another client is a
// different project.
func (importer *archiveImporter) findClientProjectByName(
	ctx context.Context,
	clientID *int64,
	name string,
) (int64, bool, error) {
	var existingID int64
	err := importer.tx.QueryRow(ctx, `
		select id
		from catalog_projects
		where workspace_id = $1 and client_id is not distinct from $2 and lower(name) = lower($3)
	`, importer.workspaceID, clientID, strings.TrimSpace(name)).Scan(&existingID)
	switch {
	case err == nil:
		return existingID, true, nil
	case errors.Is(err, pgx.ErrNoRows):
		return 0, false, nil
	default:
		return 0, false, fmt.Errorf("lookup project name %q: %w", name, err)
	}
}

func (importer *archiveImporter) syncSequences(ctx context.Context) error {
	statements := []string{
		`select setval(pg_get_serial_sequence('catalog_clients', 'id'), coalesce((select max(id) from catalog_clients), 1), true)`,
		`select setval(pg_get_serial_sequence('catalog_projects', 'id'), coalesce((select max(id) from catalog_projects), 1), true)`,
		`select setval(pg_get_serial_sequence('catalog_tags', 'id'), coalesce((select max(id) from catalog_tags), 1), true)`,
	}
	for _, statement := range statements {
		if _, err := importer.tx.Exec(ctx, statement); err != nil {
			return fmt.Errorf("sync import sequences: %w", err)
		}
	}
	return nil
}
