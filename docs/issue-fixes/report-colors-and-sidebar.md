# Summary colors and desktop navigation

- Weekly rows carry the project's stored hex color through the existing
  optional `project_color` and `project_hex_color` fields. Omit both when
  unavailable. Summary groups by project ID, falling back to client and
  project names for older responses without IDs. The table and chart
  share a color. Client and member groups use deterministic palette colors
  with collision resolution before reusing a swatch.
- At widths of 1024px and above the shell starts expanded (226px).
  The rail toggle hides the navigation panel and leaves the 47px rail.
  The main content follows the same width. A browser-local preference
  survives reloads. Storage failures leave the toggle usable in memory.
  The mobile drawer has independent state.
