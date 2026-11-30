import { describe, expect, it, vi } from "vitest";
import { approveVolunteerBatch } from "@/pages/VolunteerDashboard";

describe("批量审批", () => {
  it("继续处理其他申请并报告失败的学生", async () => {
    const first = vi.fn().mockResolvedValue(undefined);
    const second = vi.fn().mockRejectedValue(new Error("申请状态已变化"));
    const third = vi.fn().mockResolvedValue(undefined);
    const result = await approveVolunteerBatch([
      { label: "甲", operation: first },
      { label: "乙", operation: second },
      { label: "丙", operation: third },
    ]);
    expect(result).toEqual({ approved: 2, failures: ["乙：申请状态已变化"] });
    expect(first).toHaveBeenCalledOnce();
    expect(second).toHaveBeenCalledOnce();
    expect(third).toHaveBeenCalledOnce();
  });
});
