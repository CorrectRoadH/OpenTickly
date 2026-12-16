# Mobile time tracking in 0.8

The mobile shell owns the new-entry draft. Restore description, project, task, tags, billing and both clock modes after refresh or reopening. Store one versioned draft per authenticated user and workspace on this browser for up to 24 hours. Ignore malformed or expired values. Minimize keeps input. Discard, successful submission and sign-out remove it. Failed storage must not prevent editing. Never start or submit a restored draft automatically.

The scanner only requests video on explicit activation. Decode frames or a selected image locally. Release all tracks on hide, close or unmount, including pending permission requests. Accept only this origin's /timer and /timer/start links with valid start fields. Never open the decoded URL. Show a preview and require confirmation before using the existing start mutation. Do not replace a running timer. No personal data in logs, permissions at startup or new server endpoints.

## Interaction contracts

- /m/timer. Swipe to reveal continue or actions, long press or use a visible button for actions. Preserve vertical scrolling. Duplicate a stopped entry as an editable unsaved copy, split at a validated interior time with existing desktop semantics, and add favorites without changing the source. Keep delete confirmation. Use the same actions in the editor. Reuse the mobile time controls and pickers.
- /m/calendar. Long press an empty slot for an unsaved 30-minute entry. Drag a stopped block to shift both ends without altering elapsed time. Preview changes and require save. Clip every intersecting day to workspace timezone boundaries, including intervening dates and midnight-exclusive stops. Keep existing tap and keyboard paths. Calendar uses MobileTimeEntryEditor with existing entry and onClose props, plus optional mode="create" or originalEntry for a moved entry. Create mode accepts a partial time entry without id. When originalEntry is present, initialize from entry and save changes against originalEntry.id even if no other edits occur.
- /m/report. Navigate dates, switch reporting periods, compare daily durations and project shares and drill into the selected project in the current range. Preserve existing report permission and timezone semantics.
- Respect reduced motion and safe areas. Keep keyboard, touch and non-gesture alternatives. Preserve the current API, offline queue, desktop routes and translations in every supported language.

## Visual references

Authenticated iOS Toggl Track flows on Mobbin, inspected as screenshots. The app uses local API data, with no Mobbin dependency at runtime.

- [Editing a time entry](https://mobbin.com/flows/951017c4-9407-4981-bf03-b5ffd9158715) for /m/timer
- [Tracking time on calendar](https://mobbin.com/flows/b9ffc188-d104-4ec5-8980-a13f4f99ac0f) for /m/calendar
- [Reports](https://mobbin.com/flows/abf936e4-6ffd-4b18-8674-a8c8712dcbd9) for /m/report
- [QR scan](https://mobbin.com/flows/bce593fa-9a94-4dee-8f3b-caa2ed9ea79c) for the mobile composer

The owner approved the draft retention and camera scope on 2026-12-16 without an additional design review.
