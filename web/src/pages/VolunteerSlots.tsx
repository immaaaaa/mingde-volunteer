import { ChevronDown as ChevronDownIcon } from "lucide-react";
import type { ReactNode } from "react";
import { formatVolunteerMinutes } from "@/lib/volunteer-hours";

export function slotBase(name: string) {
  return name.replace(/（\d{2}-\d{2} \d{2}:\d{2}–\d{2}:\d{2}）$/, "");
}

export function renderSlots<T extends { name: string; claimed: number; minutes: number }>(
  positions: T[],
  repeat: boolean,
  render: (position: T) => ReactNode,
  renderSummary?: (name: string, items: T[]) => ReactNode,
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
      <details key={name} className="school-position-group">
        <summary className="school-position-row school-position-toggle">
          {renderSummary ? (
            renderSummary(name, items)
          ) : (
            <>
              <strong>{name}</strong>
              <span className="school-position-time">
                {items.length} 个时段 · {items.reduce((n, x) => n + x.claimed, 0)} 人次 ·{" "}
                {formatVolunteerMinutes(items.reduce((n, x) => n + x.minutes * x.claimed, 0))}
              </span>
            </>
          )}
          <ChevronDownIcon className="mu-icon-sm school-position-caret" aria-hidden="true" />
        </summary>
        <div className="school-position-group-items">{items.map(render)}</div>
      </details>
    ),
  );
}
