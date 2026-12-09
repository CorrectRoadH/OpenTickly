import type { WorkspaceMember } from "../../shared/api/generated/web/types.gen.ts";

export type MemberRateTarget = {
  email: string;
  id: number;
  name: string;
};

export function resolveMemberRateTargets(
  members: WorkspaceMember[] | undefined,
): MemberRateTarget[] {
  return (members ?? [])
    .filter(
      (member) =>
        member.id > 0 &&
        member.user_id != null &&
        (member.status === "joined" || member.status === "restored"),
    )
    .map((member) => ({
      id: member.id,
      name: member.name.trim() || member.email.trim() || `User ${member.user_id}`,
      email: member.email,
    }));
}
