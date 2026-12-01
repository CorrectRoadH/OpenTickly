---
id: local.member-status-theme-contrast
title: Member status badges use theme-aware colors
language: tsx
level: warn
tags: [local, react, accessibility]
---

Member status badges in workspace and organization directories must pair semantic background and text tokens for both themes. Avoid dark-theme Tailwind palette combinations that become unreadable in light mode. Verify text contrast of at least 4.5:1 in each theme.

```grit
language js
or {
  `"bg-emerald-900/40 text-emerald-400"`,
  `"bg-rose-900/40 text-rose-400"`,
  `"bg-amber-900/40 text-amber-400"`
} where {
  $filename <: r".*apps/website/src/(pages/members/WorkspaceMembersPage|features/settings/OrganizationMembersSection)\\.tsx"
}
```
