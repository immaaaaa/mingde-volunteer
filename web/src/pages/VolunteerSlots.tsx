import type { ReactNode } from "react";
import { formatVolunteerMinutes } from "@/lib/volunteer-hours";

function slotBase(name: string) {
  return name.replace(/（\d{2}-\d{2} \d{2}:\d{2}–\d{2}:\d{2}）$/, "");
}

export function renderSlots<T extends { name: string; claimed: number; minutes: number }>(
  positions: T[],
  repeat: boolean,
  render: (position: T) => ReactNode,
) {
  if (!repeat) return positions.map(render);
  const groups = new Map<string, T[]>();
  for (const p of positions) {
    const key = slotBase(p.name);
    const group = groups.get(key);
    if (group) group.push(p);
    else groups.set(key, [p]);
  }
  return Array.from(groups, ([name, items]) =>
    items.length === 1 ? (
      render(items[0])
    ) : (
      <details key={name}>
        <summary className="school-position-row cursor-pointer min-h-11">
          <strong>{name}</strong>
          <span>
            {items.length} 个时段 · {items.reduce((n, x) => n + x.claimed, 0)} 人次 ·{" "}
            {formatVolunteerMinutes(items.reduce((n, x) => n + x.minutes * x.claimed, 0))}
          </span>
        </summary>
        {items.map(render)}
      </details>
    ),
  );
}
