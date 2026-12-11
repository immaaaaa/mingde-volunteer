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
});
