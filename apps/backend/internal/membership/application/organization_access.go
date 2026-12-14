package application

import (
	"context"
	"errors"

	membershipdomain "opentoggl/backend/apps/backend/internal/membership/domain"
)

var (
	ErrLastAdministrator    = errors.New("another active administrator is required before leaving")
	ErrNoRemainingWorkspace = errors.New("join another workspace before leaving this organization")
)

func (service *Service) LeaveOrganization(ctx context.Context, organizationID, requesterID int64) error {
	return service.store.LeaveOrganization(ctx, organizationID, requesterID)
}

func (service *Service) OrganizationRole(ctx context.Context, organizationID, userID int64) (membershipdomain.OrganizationRole, error) {
	member, found, err := service.store.FindOrganizationMemberByUserID(ctx, organizationID, userID)
	if err != nil || !found || member.State != membershipdomain.OrganizationMemberStateJoined {
		return "", err
	}
	return member.Role, nil
}
