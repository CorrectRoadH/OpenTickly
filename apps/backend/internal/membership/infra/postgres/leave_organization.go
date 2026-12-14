package postgres

import (
	"context"
	"errors"

	membershipapplication "opentoggl/backend/apps/backend/internal/membership/application"

	"github.com/jackc/pgx/v5"
)

func (store *Store) LeaveOrganization(ctx context.Context, organizationID, requesterID int64) error {
	tx, err := store.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// Serialize simultaneous departures by the same user or from the same organization.
	if _, err = tx.Exec(ctx, "select id from identity_users where id=$1 for update", requesterID); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "select id from tenant_organizations where id=$1 for update", organizationID); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `select id from membership_organization_members where organization_id=$1 order by id for update`, organizationID); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `select m.id from membership_workspace_members m join tenant_workspaces w on w.id=m.workspace_id
 where w.organization_id=$1 or m.user_id=$2 order by m.id for update of m`, organizationID, requesterID); err != nil {
		return err
	}

	var lastAdmin bool
	err = tx.QueryRow(ctx, `select exists (
 select 1 from membership_organization_members where organization_id=$1 and state='joined' and role in ('owner','admin')
 having count(*)=1 and bool_or(user_id=$2)
 union all
 select 1 from membership_workspace_members m join tenant_workspaces w on w.id=m.workspace_id
 where w.organization_id=$1 and m.role='admin' and m.state in ('joined','restored')
 group by m.workspace_id having count(*)=1 and bool_or(m.user_id=$2)
 )`, organizationID, requesterID).Scan(&lastAdmin)
	if err != nil {
		return err
	}
	if lastAdmin {
		return membershipapplication.ErrLastAdministrator
	}
	var nextOrg, nextWorkspace int64
	err = tx.QueryRow(ctx, `select w.organization_id,w.id from tenant_workspaces w
 join membership_workspace_members m on m.workspace_id=w.id
 left join web_user_homes h on h.user_id=m.user_id
 where m.user_id=$1 and w.organization_id<>$2 and m.state in ('joined','restored')
 order by (w.id=h.workspace_id) desc,w.id limit 1`, requesterID, organizationID).Scan(&nextOrg, &nextWorkspace)
	if errors.Is(err, pgx.ErrNoRows) {
		return membershipapplication.ErrNoRemainingWorkspace
	}
	if err != nil {
		return err
	}

	result, err := tx.Exec(ctx, `update membership_workspace_members m set state='removed',invite_token=null,invite_token_expires_at=null,updated_at=now()
 from tenant_workspaces w where w.id=m.workspace_id and w.organization_id=$1 and m.user_id=$2 and m.state<>'removed'`, organizationID, requesterID)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return membershipapplication.ErrWorkspaceMemberRequired
	}
	if _, err = tx.Exec(ctx, `update membership_organization_members set state='inactive',updated_at=now()
 where organization_id=$1 and user_id=$2`, organizationID, requesterID); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `update web_user_homes set organization_id=$3,workspace_id=$4 where user_id=$2 and organization_id=$1`, organizationID, requesterID, nextOrg, nextWorkspace); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `update identity_users set default_workspace_id=$3 where id=$2 and default_workspace_id in
 (select id from tenant_workspaces where organization_id=$1)`, organizationID, requesterID, nextWorkspace); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
