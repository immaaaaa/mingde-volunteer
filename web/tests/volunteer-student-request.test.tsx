import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { schoolFetch } from "@/lib/volunteer-http";
import VolunteerStudentRequest from "@/pages/VolunteerStudentRequest";

vi.mock("@/hooks/useVolunteerDashboard", () => ({
  useVolunteerDashboard: () => ({
    data: {
      tasks: [
        { id: 1, title: "书院活动", startsAt: "2099-01-02T00:00:00Z", estimatedMinutes: 60 },
        { id: 2, title: "已批准活动", startsAt: "2099-01-02T00:00:00Z", estimatedMinutes: 60 },
        { id: 3, title: "每周值班", startsAt: "2099-01-02T00:00:00Z", estimatedMinutes: 60, allowRepeat: true },
        {
          id: 4,
          title: "岗位活动",
          startsAt: "2099-01-02T00:00:00Z",
          estimatedMinutes: 60,
          positionsEnabled: true,
          positions: [{ id: 11, name: "上午岗", startsAt: "2099-01-02T01:00:00Z", minutes: 90 }],
        },
      ],
      enrollments: [
        { taskId: 2, status: "approved" },
        { taskId: 3, status: "approved" },
      ],
    },
  }),
}));
vi.mock("@/lib/volunteer-http", () => ({ schoolFetch: vi.fn().mockResolvedValue({}) }));

describe("student hour requests", () => {
  it("requires actual times for repeat activities instead of copying the activity opening", async () => {
    render(<VolunteerStudentRequest run={vi.fn()} />);
    fireEvent.click(screen.getByLabelText("活动"));
    fireEvent.keyDown(await screen.findByRole("option", { name: "每周值班" }), { key: "Enter" });
    expect(screen.getByLabelText("活动")).toHaveTextContent("每周值班");
    expect(screen.getByLabelText("开始时间")).toHaveValue("");
    expect(screen.getByLabelText("结束时间")).toHaveValue("");
  });
  it("links duration to attendance and submits one personal pending application", async () => {
    render(
      <VolunteerStudentRequest
        run={async (action) => {
          await action();
        }}
      />,
    );
    fireEvent.click(screen.getByLabelText("活动"));
    expect(await screen.findByRole("option", { name: /已批准活动/ })).toHaveAttribute("aria-disabled", "true");
    expect(screen.getByRole("option", { name: "每周值班" })).not.toHaveAttribute("aria-disabled", "true");
    fireEvent.keyDown(screen.getByRole("option", { name: "书院活动" }), { key: "Enter" });
    expect((screen.getByLabelText("开始时间") as HTMLInputElement).value).toBe("2099-01-02T08:00");
    fireEvent.change(screen.getByLabelText("结束时间"), { target: { value: "2099-01-02T10:05" } });
    fireEvent.click(screen.getByRole("button", { name: "提交申请" }));
    await waitFor(() => expect(schoolFetch).toHaveBeenCalled());
    const options = vi.mocked(schoolFetch).mock.calls[0][1];
    expect(JSON.parse(String(options?.body))).toEqual({
      taskId: 1,
      entries: [{ minutes: 125, checkIn: "2099-01-02T00:00:00.000Z", checkOut: "2099-01-02T02:05:00.000Z" }],
    });
  });
  it("requires and submits a position for position activities", async () => {
    vi.mocked(schoolFetch).mockClear();
    render(
      <VolunteerStudentRequest
        run={async (action) => {
          await action();
        }}
      />,
    );
    fireEvent.click(screen.getByLabelText("活动"));
    fireEvent.keyDown(await screen.findByRole("option", { name: "岗位活动" }), { key: "Enter" });
    fireEvent.click(screen.getByRole("button", { name: "提交申请" }));
    expect(schoolFetch).not.toHaveBeenCalled();
    fireEvent.click(screen.getByLabelText("岗位"));
    fireEvent.keyDown(await screen.findByRole("option", { name: "上午岗" }), { key: "Enter" });
    expect(screen.getByLabelText("开始时间")).toHaveValue("2099-01-02T09:00");
    expect(screen.getByLabelText("结束时间")).toHaveValue("2099-01-02T10:30");
    expect(screen.getByLabelText("录入时长（小时）")).toHaveValue(1.5);
    fireEvent.click(screen.getByRole("button", { name: "提交申请" }));
    await waitFor(() => expect(schoolFetch).toHaveBeenCalled());
    const options = vi.mocked(schoolFetch).mock.calls[0][1];
    expect(JSON.parse(String(options?.body))).toEqual({
      taskId: 4,
      entries: [{ positionId: 11, minutes: 90, checkIn: "2099-01-02T01:00:00.000Z", checkOut: "2099-01-02T02:30:00.000Z" }],
    });
  });
});
