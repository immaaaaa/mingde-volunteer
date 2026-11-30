import { describe, expect, it } from "vitest";
import { beijingMonth } from "@/pages/VolunteerHoursExports";

describe("导出默认月份", () => {
  it("按北京时间计算，包括跨月和跨年", () => {
    expect(beijingMonth(new Date("2026-12-31T15:59:59Z"))).toBe("2026-12");
    expect(beijingMonth(new Date("2026-12-31T16:00:00Z"))).toBe("2027-01");
    expect(beijingMonth(new Date("2026-02-28T16:00:00Z"))).toBe("2026-03");
  });
});
