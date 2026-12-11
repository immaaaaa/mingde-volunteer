import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { volunteerCheckout, volunteerDuration } from "@/lib/volunteer-time";
import VolunteerDirectHours from "@/pages/VolunteerDirectHours";

const { request, records } = vi.hoisted(() => ({
  request: vi.fn(),
  records: [] as { taskId: number; studentId: number; studentName: string; status: string; reviewRevision: number }[],
}));
vi.mock("@/lib/volunteer-http", () => ({ schoolFetch: request }));
vi.mock("@/hooks/useVolunteerDashboard", () => ({
  useVolunteerDashboard: () => ({
    data: {
      tasks: [
        { id: 1, title: "活动", startsAt: "2099-01-02T00:00:00Z", estimatedMinutes: 60, reviewerStudentId: 2 },
        { id: 2, title: "长期活动", startsAt: "2099-01-01T00:00:00Z", estimatedMinutes: 60, allowRepeat: true },
      ],
    },
  }),
  useVolunteerReviewerCandidates: () => ({
    data: {
      students: [
        { studentId: 1, name: "张三", username: "001" },
        { studentId: 2, name: "李四", username: "002" },
        { studentId: 3, name: "李四", username: "003" },
      ],
    },
  }),
  useVolunteerHoursRecords: () => ({ data: { records } }),
}));

beforeEach(() => {
  request.mockClear();
  records.length = 0;
});

describe("工时时间联动", () => {
  it("does not prefill the opening date into repeat participation or pasted student rows", async () => {
    render(<VolunteerDirectHours fixedTaskId={2} run={vi.fn()} />);
    await waitFor(() => expect(screen.getByLabelText("批准工时（小时）")).toHaveValue(1));
    expect(screen.getByLabelText("签到时间")).toHaveValue("");
    expect(screen.getByLabelText("签退时间")).toHaveValue("");
    fireEvent.change(screen.getByLabelText("粘贴学生姓名（每行一个）"), { target: { value: "张三" } });
    const times = [...document.querySelectorAll<HTMLInputElement>('input[type="datetime-local"]')];
    expect(times.length).toBeGreaterThan(2);
    expect(times.every((input) => input.value === "")).toBe(true);
  });
  it("允许确认调整已有获批记录并带上原版本号", async () => {
    records.push({ taskId: 1, studentId: 1, studentName: "张三", status: "approved", reviewRevision: 7 });
    request.mockResolvedValue({ json: async () => ({ taskId: 1, imported: [1], failed: {} }) });
    render(
      <VolunteerDirectHours
        fixedTaskId={1}
        run={async (operation) => {
          await operation();
        }}
      />,
    );
    fireEvent.change(screen.getByLabelText("粘贴学生姓名（每行一个）"), { target: { value: "张三" } });
    fireEvent.click(screen.getByRole("button", { name: "录入工时" }));
    fireEvent.click(await screen.findByRole("radio", { name: "按本次填写调整原记录" }));
    fireEvent.click(screen.getByRole("button", { name: "确认录入" }));
    await waitFor(() => expect(request).toHaveBeenCalledTimes(1));
    expect(JSON.parse(request.mock.calls[0][1].body).entries[0]).toMatchObject({
      studentId: 1,
      revision: 7,
      expectedStatus: "approved",
      choice: "replace",
    });
  });
  it("在活动详情中固定当前活动并初始化时间", async () => {
    render(
      <VolunteerDirectHours
        fixedTaskId={1}
        run={async (operation) => {
          await operation();
        }}
      />,
    );
    expect(screen.getByLabelText("选择活动")).not.toBeDisabled();
    expect(screen.getByLabelText("选择活动")).toHaveTextContent(/^活动$/);
    await waitFor(() => expect(screen.getByLabelText("批准工时（小时）")).toHaveValue(1));
    expect(screen.getByLabelText("签到时间")).toHaveValue("2099-01-02T08:00");
    expect(screen.getByLabelText("签退时间")).toHaveValue("2099-01-02T09:00");
  });
  it("支持次日签退并按实际分钟反算", () => {
    expect(volunteerCheckout("2026-12-04T23:00", "2")).toBe("2026-12-05T01:00");
    expect(volunteerCheckout("2026-12-04T23:00", "invalid")).toBe("");
    expect(Math.round(Number(volunteerDuration("2026-12-04T23:00", "2026-12-05T01:05")) * 60)).toBe(125);
    expect(volunteerDuration("2026-12-04T12:00", "2026-12-04T11:00")).toBe("");
    expect(volunteerDuration("2026-12-04T12:00", "2026-12-05T12:05")).toBe("");
  });

  it("导入唯一匹配学生，并将不存在与重名学生列入失败名单", async () => {
    request.mockResolvedValue({ json: async () => ({ taskId: 1, imported: [1], failed: {} }) });
    const run = vi.fn(async (operation: () => Promise<unknown>) => {
      await operation();
    });
    render(<VolunteerDirectHours run={run} />);
    fireEvent.click(screen.getByLabelText("选择活动"));
    fireEvent.keyDown(await screen.findByRole("option", { name: "活动" }), { key: "Enter" });
    fireEvent.change(screen.getByLabelText("粘贴学生姓名（每行一个）"), { target: { value: "张三\n李四\n不存在" } });
    fireEvent.click(screen.getByRole("button", { name: "录入工时" }));
    await waitFor(() => expect(request).toHaveBeenCalledTimes(1));
    const payload = JSON.parse(request.mock.calls[0][1].body);
    expect(payload.partial).toBe(true);
    expect(payload.entries.map((entry: { studentId: number }) => entry.studentId)).toEqual([1]);
    expect(await screen.findByRole("heading", { name: "以下学生信息导入失败" })).toBeTruthy();
    expect((screen.getByLabelText("导入失败名单") as HTMLTextAreaElement).value).toContain("李四：存在重名");
    expect((screen.getByLabelText("导入失败名单") as HTMLTextAreaElement).value).toContain("不存在：未找到学生");
    expect(screen.getByRole("button", { name: "复制失败名单" })).toBeTruthy();
  });
});
