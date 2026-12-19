import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { monthStart, taskList } from "@/lib/volunteer-task-period";
import { VolunteerTaskPositionSchema, VolunteerTaskSchema } from "@/types/proto/api/volunteer_service_pb";

const NOW = Date.parse("2026-12-19T08:00:00Z"); // 2026-12-19 16:00 北京时间

function single(id: number, startsAt: string, endsAt = startsAt) {
  return create(VolunteerTaskSchema, {
    id,
    title: `活动 ${id}`,
    startsAt,
    deadline: endsAt,
    positionsEnabled: true,
    positions: [create(VolunteerTaskPositionSchema, { startsAt, endsAt })],
  });
}

describe("volunteer task periods", () => {
  it("starts each month at Beijing time and lists newest first", () => {
    expect(monthStart(Date.parse("2026-12-31T16:00:00Z"), 0)).toBe(Date.parse("2027-01-01T00:00:00+08:00"));
    expect(monthStart(NOW, -1)).toBe(Date.parse("2026-11-01T00:00:00+08:00"));
    expect(monthStart(NOW, 1)).toBe(Date.parse("2027-01-01T00:00:00+08:00"));

    const tasks = [
      single(1, "2026-12-02T09:00:00+08:00"),
      single(2, "2026-12-20T09:00:00+08:00"),
      single(3, "2026-12-05T09:00:00+08:00"),
      single(4, "2026-01-15T09:00:00+08:00"),
      single(5, "2027-01-03T09:00:00+08:00"),
    ];
    const { visibleTasks, hasFuture } = taskList(tasks, NOW, "current");
    expect(visibleTasks.map((task) => task.id)).toEqual([2, 3, 1]);
    expect(hasFuture).toBe(true);
  });

  it("keeps last month, older history and future apart", () => {
    const tasks = [
      single(1, "2026-12-05T09:00:00+08:00"),
      single(2, "2026-11-05T09:00:00+08:00"),
      single(3, "2026-10-05T09:00:00+08:00"),
      single(4, "2027-01-03T09:00:00+08:00"),
    ];
    expect(taskList(tasks, NOW, "previous").visibleTasks.map((task) => task.id)).toEqual([2]);
    expect(taskList(tasks, NOW, "history").visibleTasks.map((task) => task.id)).toEqual([3]);
    expect(taskList(tasks, NOW, "future").visibleTasks.map((task) => task.id)).toEqual([4]);
  });

  it("puts a long activity in each month it overlaps and uses its last position end", () => {
    const long = create(VolunteerTaskSchema, {
      id: 7,
      title: "跨月活动",
      startsAt: "2026-11-15T09:00:00+08:00",
      deadline: "2026-12-20T18:00:00+08:00",
      allowRepeat: true,
      participationStart: "2026-11-15",
      participationEnd: "2026-12-20",
    });
    const positions = create(VolunteerTaskSchema, {
      id: 8,
      title: "多岗位",
      startsAt: "2026-12-01T09:00:00+08:00",
      deadline: "2026-12-02T18:00:00+08:00",
      positionsEnabled: true,
      positions: [
        create(VolunteerTaskPositionSchema, { startsAt: "2026-12-01T09:00:00+08:00", endsAt: "2026-12-01T12:00:00+08:00" }),
        create(VolunteerTaskPositionSchema, { startsAt: "2026-12-02T14:00:00+08:00", endsAt: "2026-12-02T18:00:00+08:00" }),
      ],
    });
    const tasks = [long, positions];
    expect(taskList(tasks, NOW, "current").visibleTasks.map((task) => task.id)).toEqual([8, 7]);
    expect(taskList(tasks, NOW, "previous").visibleTasks.map((task) => task.id)).toEqual([7]);
    expect(taskList(tasks, NOW, "history").visibleTasks).toEqual([]);
  });

  it("ends the previous month with the task that ended on its last day", () => {
    const tasks = [single(1, "2026-10-31T18:00:00+08:00"), single(2, "2026-11-30T18:00:00+08:00"), single(3, "2026-11-01T09:00:00+08:00")];
    expect(taskList(tasks, NOW, "history").visibleTasks.map((task) => task.id)).toEqual([1]);
    expect(taskList(tasks, NOW, "previous").visibleTasks.map((task) => task.id)).toEqual([2, 3]);
  });
});
