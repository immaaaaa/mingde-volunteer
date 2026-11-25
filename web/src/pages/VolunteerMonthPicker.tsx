import { Button, buttonClasses, Popover } from "@usememos/ui";
import { ChevronLeft, ChevronRight, ChevronsUpDown } from "lucide-react";
import { useState } from "react";

const months = Array.from({ length: 12 }, (_, index) => index + 1);

export default function VolunteerMonthPicker({
  year,
  month,
  activeMonths,
  onSelect,
  onMove,
  onCurrentMonth,
}: {
  year: number;
  month: number;
  activeMonths: Set<number>;
  onSelect: (month: number) => void;
  onMove: (step: number) => void;
  onCurrentMonth: () => void;
}) {
  const [open, setOpen] = useState(false);
  function select(value: number) {
    onSelect(value);
    setOpen(false);
  }
  return (
    <div className="school-actions" role="group" aria-label="热力图月份">
      <Button variant="ghost" aria-label="上个月" icon={<ChevronLeft />} disabled={!month} onClick={() => onMove(-1)} />
      <Popover.Root open={open} onOpenChange={setOpen}>
        <Popover.Trigger
          className={`${buttonClasses({ variant: "neutral" })} inline-flex items-center gap-2 whitespace-nowrap`}
          aria-label={`选择月份，当前为${year}年${month ? `${month}月` : "全年"}`}
        >
          <span>
            {year} 年{month ? ` ${month} 月` : " · 全年"}
          </span>
          <ChevronsUpDown className="mu-icon-sm" aria-hidden="true" />
        </Popover.Trigger>
        <Popover.Popup align="start" className="grid w-60 gap-2">
          <Button variant={month === 0 ? "primary" : "neutral"} aria-pressed={month === 0} onClick={() => select(0)}>
            全年
          </Button>
          <div className="grid grid-cols-3 gap-1">
            {months.map((value) => (
              <Button
                key={value}
                variant={month === value ? "primary" : "ghost"}
                aria-pressed={month === value}
                className={activeMonths.has(value) || month === value ? undefined : "text-mu-text-secondary"}
                onClick={() => select(value)}
              >
                {value} 月
              </Button>
            ))}
          </div>
        </Popover.Popup>
      </Popover.Root>
      <Button variant="ghost" aria-label="下个月" icon={<ChevronRight />} disabled={!month} onClick={() => onMove(1)} />
      <Button variant="ghost" onClick={onCurrentMonth}>
        本月
      </Button>
    </div>
  );
}
