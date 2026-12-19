import type { VolunteerTask } from "@/types/proto/api/volunteer_service_pb";

export const taskPeriods = { current: "本月活动", previous: "上月活动", history: "历史活动", future: "未来活动" };
export type TaskPeriod = keyof typeof taskPeriods;

const offset = 8 * 3600000;

export function monthStart(now: number, delta: number) {
  const beijing = new Date(now + offset);
  return Date.UTC(beijing.getUTCFullYear(), beijing.getUTCMonth() + delta, 1) - offset;
}

export function taskList(tasks: VolunteerTask[], now: number, period: TaskPeriod) {
  const current = monthStart(now, 0);
  const next = monthStart(now, 1);
  const previous = monthStart(now, -1);
  const dated = tasks.map((task) => {
    const range = task.allowRepeat && !task.positionsEnabled;
    const start = range ? Date.parse(task.participationStart + "T00:00:00+08:00") : Date.parse(task.startsAt);
    const end = range
      ? Date.parse(task.participationEnd + "T23:59:59+08:00")
      : task.positionsEnabled
        ? Math.max(start, ...task.positions.map((p) => Date.parse(p.endsAt)))
        : start;
    return { task, start, end };
  });
  const visible = dated.filter(({ start, end }) => {
    switch (period) {
      case "current":
        return start < next && end >= current;
      case "previous":
        return start < current && end >= previous;
      case "history":
        return end < previous;
      case "future":
        return start >= next;
    }
  });
  visible.sort((a, b) => b.start - a.start || b.task.id - a.task.id);
  return { visibleTasks: visible.map((item) => item.task), hasFuture: dated.some((item) => item.start >= next) };
}
