package bootstrap

import (
	"context"
	"strings"
	"sync"

	billingapplication "opentoggl/backend/apps/backend/internal/billing/application"
	webapi "opentoggl/backend/apps/backend/internal/http/generated/web"
	identityapplication "opentoggl/backend/apps/backend/internal/identity/application"
	identitydomain "opentoggl/backend/apps/backend/internal/identity/domain"
	identityweb "opentoggl/backend/apps/backend/internal/identity/transport/http/web"
	membershipapplication "opentoggl/backend/apps/backend/internal/membership/application"
	membershipdomain "opentoggl/backend/apps/backend/internal/membership/domain"
	tenantapplication "opentoggl/backend/apps/backend/internal/tenant/application"
	tenantdomain "opentoggl/backend/apps/backend/internal/tenant/domain"
	tenantweb "opentoggl/backend/apps/backend/internal/tenant/transport/http/web"

	"github.com/samber/lo"
)

type billingBackedSessionShell struct {
	tenant     *tenantapplication.Service
	billing    *billingapplication.Service
	identity   *identityapplication.Service
	membership *membershipapplication.Service
	userHomes  userHomeRepository

	mu sync.Mutex
}

type sessionHome struct {
	organizationID int64
	workspaceID    int64
}

func newBillingBackedSessionShell(
	tenant *tenantapplication.Service,
	billing *billingapplication.Service,
	identity *identityapplication.Service,
	membership *membershipapplication.Service,
	userHomes userHomeRepository,
) *billingBackedSessionShell {
	return &billingBackedSessionShell{
		tenant:     tenant,
		billing:    billing,
		identity:   identity,
		membership: membership,
		userHomes:  userHomes,
	}
}

func (provider *billingBackedSessionShell) SessionShell(
	ctx context.Context,
	user identityapplication.UserSnapshot,
) (identityweb.SessionShellData, error) {
	home, err := provider.ensureHome(ctx, user)
	if err != nil {
		return identityweb.SessionShellData{}, err
	}

	organization, err := provider.tenant.GetOrganization(ctx, tenantdomain.OrganizationID(home.organizationID))
	if err != nil {
		return identityweb.SessionShellData{}, err
	}
	workspace, err := provider.tenant.GetWorkspace(ctx, tenantdomain.WorkspaceID(home.workspaceID))
	if err != nil {
		return identityweb.SessionShellData{}, err
	}
	capabilities, err := provider.billing.WorkspaceCapabilitySnapshot(ctx, home.workspaceID)
	if err != nil {
		return identityweb.SessionShellData{}, err
	}
	quota, _, err := provider.billing.WorkspaceQuotaSnapshot(ctx, home.workspaceID)
	if err != nil {
		return identityweb.SessionShellData{}, err
	}
	organizations, err := provider.tenant.ListOrganizationsByUserID(ctx, user.ID)
	if err != nil {
		return identityweb.SessionShellData{}, err
	}
	workspaces, err := provider.tenant.ListWorkspacesByUserID(ctx, user.ID)
	if err != nil {
		return identityweb.SessionShellData{}, err
	}
	organizationBodies := make([]webapi.OrganizationSettings, 0, len(organizations))
	for _, organization := range organizations {
		body := tenantweb.OrganizationBody(organization)
		body.Admin = false
		members, err := provider.membership.ListOrganizationMembers(ctx, int64(organization.ID))
		if err != nil {
			return identityweb.SessionShellData{}, err
		}
		for _, member := range members {
			if member.UserID == user.ID && member.State == membershipdomain.OrganizationMemberStateJoined &&
				(member.Role == membershipdomain.OrganizationRoleAdmin || member.Role == membershipdomain.OrganizationRoleOwner) {
				body.Admin = true
				break
			}
		}
		organizationBodies = append(organizationBodies, body)
	}
	workspaceBodies := make([]webapi.WorkspaceSettings, 0, len(workspaces))
	for _, workspace := range workspaces {
		body := tenantweb.WorkspaceBody(workspace)
		body.Admin = false
		body.Role = ""
		member, found, err := provider.membership.FindWorkspaceMemberByUserID(ctx, int64(workspace.ID), user.ID)
		if err != nil {
			return identityweb.SessionShellData{}, err
		}
		if found && (member.State == membershipdomain.WorkspaceMemberStateJoined || member.State == membershipdomain.WorkspaceMemberStateRestored) {
			body.Admin = member.Role == membershipdomain.WorkspaceRoleAdmin
			body.Role = string(member.Role)
		}
		workspaceBodies = append(workspaceBodies, body)
	}

	return identityweb.SessionShellData{
		CurrentOrganizationID:    lo.ToPtr(int(home.organizationID)),
		CurrentWorkspaceID:       lo.ToPtr(int(home.workspaceID)),
		OrganizationSubscription: tenantweb.SubscriptionBody(organization.Commercial),
		WorkspaceSubscription:    tenantweb.SubscriptionBody(workspace.Commercial),
		Organizations:            organizationBodies,
		Workspaces:               workspaceBodies,
		WorkspaceCapabilities:    tenantweb.CapabilitySnapshotToWeb(capabilities),
		WorkspaceQuota:           tenantweb.QuotaWindowToWeb(quota),
	}, nil
}

func (provider *billingBackedSessionShell) ensureHome(
	ctx context.Context,
	user identityapplication.UserSnapshot,
) (sessionHome, error) {
	provider.mu.Lock()
	defer provider.mu.Unlock()

	workspaces, err := provider.tenant.ListWorkspacesByUserID(ctx, user.ID)
	if err != nil {
		return sessionHome{}, err
	}
	organizationID, workspaceID, found, err := provider.userHomes.FindByUserID(ctx, user.ID)
	if err != nil {
		return sessionHome{}, err
	}
	if len(workspaces) > 0 {
		selected := workspaces[0]
		for _, workspace := range workspaces {
			if int64(workspace.ID) == user.DefaultWorkspaceID {
				selected = workspace
			}
		}
		for _, workspace := range workspaces {
			if found && int64(workspace.ID) == workspaceID && int64(workspace.OrganizationID) == organizationID {
				selected = workspace
				break
			}
		}
		home := sessionHome{organizationID: int64(selected.OrganizationID), workspaceID: int64(selected.ID)}
		if !found || home.organizationID != organizationID || home.workspaceID != workspaceID {
			if err := provider.userHomes.Save(ctx, user.ID, home.organizationID, home.workspaceID); err != nil {
				return sessionHome{}, err
			}
		}
		if err := provider.ensureDefaultWorkspace(ctx, user, home, workspaces); err != nil {
			return sessionHome{}, err
		}
		return home, nil
	}

	created, err := provider.tenant.CreateOrganization(ctx, tenantapplication.CreateOrganizationCommand{
		Name:          defaultOrganizationName(user),
		WorkspaceName: defaultWorkspaceName(user),
	})
	if err != nil {
		return sessionHome{}, err
	}

	home := sessionHome{
		organizationID: int64(created.OrganizationID),
		workspaceID:    int64(created.WorkspaceID),
	}
	if err := provider.userHomes.Save(ctx, user.ID, home.organizationID, home.workspaceID); err != nil {
		return sessionHome{}, err
	}
	if err := provider.ensureOrganizationOwner(ctx, user, home); err != nil {
		return sessionHome{}, err
	}
	if err := provider.ensureWorkspaceOwner(ctx, user, home); err != nil {
		return sessionHome{}, err
	}
	if err := provider.ensureDefaultWorkspace(ctx, user, home, nil); err != nil {
		return sessionHome{}, err
	}
	return home, nil
}

func (provider *billingBackedSessionShell) ensureOrganizationOwner(
	ctx context.Context,
	user identityapplication.UserSnapshot,
	home sessionHome,
) error {
	_, err := provider.membership.EnsureOrganizationMember(ctx, membershipapplication.EnsureOrganizationMemberCommand{
		OrganizationID: home.organizationID,
		UserID:         user.ID,
		Role:           membershipdomain.OrganizationRoleOwner,
	})
	return err
}

func (provider *billingBackedSessionShell) ensureWorkspaceOwner(
	ctx context.Context,
	user identityapplication.UserSnapshot,
	home sessionHome,
) error {
	_, err := provider.membership.EnsureWorkspaceOwner(ctx, membershipapplication.EnsureWorkspaceOwnerCommand{
		WorkspaceID: home.workspaceID,
		UserID:      user.ID,
	})
	return err
}

func (provider *billingBackedSessionShell) ensureDefaultWorkspace(
	ctx context.Context,
	user identityapplication.UserSnapshot,
	home sessionHome,
	workspaces []tenantapplication.WorkspaceView,
) error {
	for _, workspace := range workspaces {
		if int64(workspace.ID) == user.DefaultWorkspaceID {
			return nil
		}
	}

	_, err := provider.identity.UpdateProfile(ctx, user.ID, identitydomain.ProfileUpdate{
		DefaultWorkspaceID: lo.ToPtr(home.workspaceID),
	})
	return err
}

func defaultOrganizationName(user identityapplication.UserSnapshot) string {
	if strings.TrimSpace(user.FullName) == "" {
		return "My Organization"
	}
	return strings.TrimSpace(user.FullName) + " Organization"
}

func defaultWorkspaceName(user identityapplication.UserSnapshot) string {
	if strings.TrimSpace(user.FullName) == "" {
		return "My Workspace"
	}
	return strings.TrimSpace(user.FullName) + " Workspace"
}
