export type MemberPageSettings = {
  onlyAdminsMayCreateTags: boolean;
  onlyAdminsSeeTeamDashboard: boolean;
};

/** Limit direct page navigation as well as sidebar links. API authorization is separate. */
export function memberCanViewPath(pathname: string, settings: MemberPageSettings): boolean {
  const path = pathname.replace(/\/$/, "") || "/";
  if (["/", "/account", "/profile", "/timer", "/timer/start"].includes(path)) return true;
  if (/^\/projects\/\d+\/list$/.test(path)) return true;
  if (/^\/workspaces\/\d+\/projects$/.test(path)) return true;
  if (/^\/workspaces\/\d+\/reports(?:\/(summary|detailed))?$/.test(path)) return true;
  if (path === "/overview") return !settings.onlyAdminsSeeTeamDashboard;
  if (/^\/workspaces\/\d+\/tags(?:\/\d+)?$/.test(path)) return !settings.onlyAdminsMayCreateTags;
  return false;
}
