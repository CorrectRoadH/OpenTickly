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
