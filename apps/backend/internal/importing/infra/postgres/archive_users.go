package postgres

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"

	importingapplication "opentoggl/backend/apps/backend/internal/importing/application"
	membershipdomain "opentoggl/backend/apps/backend/internal/membership/domain"

	"github.com/jackc/pgx/v5"
)

func (importer *archiveImporter) importWorkspaceUsers(ctx context.Context) error {
	for _, workspaceUser := range importer.archive.WorkspaceUsers.Items {
		workspaceUser.Email = strings.ToLower(strings.TrimSpace(workspaceUser.Email))
		if workspaceUser.Email == "" {
			workspaceUser.Email = "imported-" + strings.ToLower(rand.Text()) + "@example.invalid"
		}
		workspaceUser.Name = strings.TrimSpace(workspaceUser.Name)
		if workspaceUser.Name == "" {
			workspaceUser.Name = workspaceUser.Email
		}
		userID, err := importer.ensureIdentityUser(ctx, workspaceUser)
		if err != nil {
			return err
		}
		importer.userIDs.Add(workspaceUser.UID, userID)
		if err := importer.ensureWorkspaceMember(ctx, workspaceUser, userID); err != nil {
			return err
		}
	}
	return nil
}

func (importer *archiveImporter) ensureIdentityUser(
	ctx context.Context,
	user importingapplication.ImportedWorkspaceUser,
) (int64, error) {
	var id int64
	var allowed bool
	err := importer.tx.QueryRow(ctx, `
		select u.id, count(*) over () = 1 and (
			u.id = $2 or exists (
				select 1 from membership_workspace_members m
				where m.workspace_id = $3 and m.user_id = u.id
					and m.state in ('joined', 'restored', 'disabled')
			)
		)
		from identity_users u
		where lower(btrim(u.email)) = $1
	`, user.Email, importer.requestedBy, importer.workspaceID).Scan(&id, &allowed)
	switch {
	case err == nil:
		if !allowed {
			return 0, fmt.Errorf("%w: workspace user email conflict", importingapplication.ErrImportArchiveInvalid)
		}
		return id, nil
	case !errors.Is(err, pgx.ErrNoRows):
		return 0, fmt.Errorf("resolve imported identity: %w", err)
	}

	timezone := strings.TrimSpace(user.Timezone)
	if timezone == "" {
		timezone = "UTC"
	}
	err = importer.tx.QueryRow(ctx, `
		insert into identity_users (
			email, full_name, password_hash, api_token, timezone, default_workspace_id,
			state, product_emails_disable_code, weekly_report_disable_code
		) values ($1, $2, $3, $4, $5, $6, 'active', $7, $8)
		returning id
	`, user.Email, user.Name, rand.Text(), rand.Text(), timezone, importer.workspaceID, rand.Text(), rand.Text()).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("insert imported identity: %w", err)
	}
	return id, nil
}

func (importer *archiveImporter) ensureWorkspaceMember(
	ctx context.Context,
	user importingapplication.ImportedWorkspaceUser,
	userID int64,
) error {
	_, err := importer.tx.Exec(ctx, `
		insert into membership_workspace_members as current_member (
			workspace_id, user_id, email, full_name, role, state, created_by
		) values ($1, $2, $3, $4, $5, $6, $7)
		on conflict (workspace_id, user_id) where user_id is not null do update
		set email = excluded.email,
			full_name = excluded.full_name,
			role = case when current_member.role = 'admin' then 'admin' else excluded.role end,
			state = case when current_member.role = 'admin' then 'joined' else excluded.state end,
			updated_at = now()
	`, importer.workspaceID, userID, user.Email, user.Name, importedWorkspaceRole(user), importedWorkspaceState(user), importer.requestedBy)
	if err != nil {
		return fmt.Errorf("import workspace member for user %d: %w", userID, err)
	}
	return nil
}

func importedWorkspaceRole(user importingapplication.ImportedWorkspaceUser) membershipdomain.WorkspaceRole {
	switch strings.ToLower(strings.TrimSpace(user.Role)) {
	case "owner", "admin":
		return membershipdomain.WorkspaceRoleAdmin
	default:
		if user.Admin {
			return membershipdomain.WorkspaceRoleAdmin
		}
		return membershipdomain.WorkspaceRoleMember
	}
}

func importedWorkspaceState(user importingapplication.ImportedWorkspaceUser) membershipdomain.WorkspaceMemberState {
	if user.Active {
		return membershipdomain.WorkspaceMemberStateJoined
	}
	return membershipdomain.WorkspaceMemberStateDisabled
}
