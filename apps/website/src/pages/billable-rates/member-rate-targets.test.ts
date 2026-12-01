import { describe, expect, it } from "vite-plus/test";

import { resolveMemberRateTargets } from "./member-rate-targets.ts";

describe("resolveMemberRateTargets", () => {
  it("uses workspace membership IDs and excludes invited or disabled members", () => {
    expect(
      resolveMemberRateTargets([
        {
          id: 4,
          user_id: 2,
          workspace_id: 1,
          email: "joined@example.com",
          name: "Joined member",
          role: "member",
          status: "joined",
          hourly_rate: 0,
          labor_cost: 0,
        },
        {
          id: 5,
          workspace_id: 1,
          email: "invited@example.com",
          name: "Invited member",
          role: "member",
          status: "invited",
          hourly_rate: 0,
          labor_cost: 0,
        },
        {
          id: 6,
          user_id: 3,
          workspace_id: 1,
          email: "disabled@example.com",
          name: "Disabled member",
          role: "member",
          status: "disabled",
          hourly_rate: 0,
          labor_cost: 0,
        },
      ]),
    ).toEqual([{ id: 4, name: "Joined member", email: "joined@example.com" }]);
  });
});
