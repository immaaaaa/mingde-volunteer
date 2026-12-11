import { fireEvent, render, screen, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import VolunteerHoursOverview from "@/pages/VolunteerHoursOverview";

const activities = [
  { id: 1, title: "活动甲", startsAt: "2025-01-02T00:00:00Z" },
  { id: 2, title: "活动乙", startsAt: "2025-01-03T00:00:00Z" },
  { id: 3, title: "活动丙", startsAt: "2025-02-03T00:00:00Z" },
];
vi.mock("@/hooks/useVolunteerDashboard", () => ({
  useVolunteerActivityDates: () => ({ data: activities }),
  useVolunteerApprovedHours: () => ({
    data: {
      records: activities.map((activity) => ({
        taskId: activity.id,
        taskTitle: activity.title,
        startsAt: activity.startsAt,
        studentId: activity.id === 3 ? 2 : 1,
        studentName: "学生",
        studentUsername: "001",
        approvedHourTenths: 10,
        approvedMinutes: 60,
      })),
    },
  }),
}));
vi.mock("@/components/ActivityCalendar", () => ({ ACTIVITY_CHIP_TINTS: {}, MonthCalendar: () => <div data-testid="daily-calendar" /> }));
vi.mock("@/components/StatisticsView/MonthNavigator", () => ({ MonthNavigator: () => null }));
vi.mock("@/pages/VolunteerHourRecordTable", () => ({
  default: ({ records }: { records: unknown[] }) => <div data-testid="records-count">{records.length}</div>,
}));

describe("全年月度热力格", () => {
  it("切换年份后只显示十二个月，并在按月统计学生时去重", async () => {
    render(<VolunteerHoursOverview dateFormatter={new Intl.DateTimeFormat("zh-CN")} run={vi.fn()} />);
    expect(screen.getByLabelText("月份")).toBeTruthy();
    expect(screen.getByTestId("daily-calendar")).toBeTruthy();
    fireEvent.click(screen.getByLabelText("统计范围"));
    fireEvent.keyDown(await screen.findByRole("option", { name: "当年" }), { key: "Enter" });
    expect(screen.queryByLabelText("月份")).toBeNull();
    expect(screen.queryByTestId("daily-calendar")).toBeNull();
    fireEvent.click(screen.getByLabelText("年份"));
    fireEvent.click(await screen.findByRole("button", { name: "2025" }));
    const grid = screen.getByRole("group", { name: "2025年月度活动分布" });
    expect(within(grid).getAllByRole("button")).toHaveLength(12);
    expect(screen.getByLabelText("热力指标")).toHaveTextContent("总义工时");
    fireEvent.click(screen.getByLabelText("热力指标"));
    fireEvent.keyDown(await screen.findByRole("option", { name: "活动数" }), { key: "Enter" });
    expect(within(grid).getByRole("button", { name: "1月 · 活动数 2 项" })).toBeTruthy();
    fireEvent.click(screen.getByLabelText("热力指标"));
    fireEvent.keyDown(await screen.findByRole("option", { name: "获批学生数" }), { key: "Enter" });
    fireEvent.click(within(grid).getByRole("button", { name: "1月 · 获批学生数 1 人" }));
    expect(screen.getByTestId("records-count").textContent).toBe("2");
    fireEvent.click(screen.getByLabelText("年份"));
    fireEvent.click(await screen.findByRole("button", { name: String(new Date().getFullYear()) }));
    expect(screen.getByTestId("records-count").textContent).toBe("0");
    fireEvent.click(screen.getByLabelText("年份"));
    fireEvent.click(await screen.findByRole("button", { name: "后十二年" }));
    fireEvent.click(screen.getByRole("button", { name: "2031" }));
    expect(within(screen.getByRole("group", { name: "2031年月度活动分布" })).getAllByRole("button")).toHaveLength(12);
  });
});
