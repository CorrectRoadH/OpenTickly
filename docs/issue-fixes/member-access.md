# Workspace member access

The session bootstrap reports each workspace member's stored role. It must not
mark every workspace and organization as admin. Admin navigation and direct
page routes follow that role.

Members can use the timer, see public projects and private projects assigned to
them (directly or through a group), and view reports containing only their own
time entries. Project and task APIs apply the same visibility rule. Project
team, member, rate, invoice, goal, integration, import, audit, subscription,
and workspace settings endpoints require an admin role. Direct URLs and API
requests remain protected even when the sidebar hides those pages.

Workspace settings can grant all members access to the team activity overview,
project and client creation, or tag creation. The Tags page appears for members
only when tag creation is allowed. Timer tag reads remain available so existing
tags can still be selected on time entries.

The member project page uses the project directory table and local filters for
accessible projects. It omits management controls and team-wide tracked time.
The member report page offers summary and detailed views. Admins retain the
full project and report controls.

## Integration with existing workspace permissions

The own-entry restriction applies when `limit_public_project_data` is enabled.
Otherwise weekly, summary and detailed reports (including exports, totals and
user trends) include teammates' unassigned time and time on public or assigned
projects. Entries on other private projects stay hidden. Profitability remains
admin-only. Members may read the team directory for an enabled overview and
project assignments without labor costs for visible projects. When project
creation is enabled for members, they can also list clients and create projects.

Leaving an organization removes only the caller's access. Preserve a usable
workspace and the last active administrator of each affected scope. Reject the
operation if either invariant cannot be maintained.

## Archive identities

An archive UID identifies references inside the archive only. Allocate new
identities locally. Never update an existing login from archive data. Only
reuse a normalized email for the requester or an existing target workspace
member. Roll back the import on an unrelated existing email.
