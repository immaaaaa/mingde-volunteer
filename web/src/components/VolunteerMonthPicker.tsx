import { Button, Popover } from "@usememos/ui";
import { CalendarDays, ChevronLeft, ChevronRight } from "lucide-react";
import { useRef, useState } from "react";
import { SchoolGlassField } from "@/components/SchoolGlassField";
import "./volunteer-effects/VolunteerMonthPicker.css";

export default function VolunteerMonthPicker({
  id,
  name,
  value,
  onValueChange,
}: {
  id: string;
  name?: string;
  value: string;
  onValueChange: (value: string) => void;
}) {
  if (!/^[0-9]{4}-(0[1-9]|1[0-2])$/.test(value) || Number(value.slice(0, 4)) < 1) {
    throw new Error("VolunteerMonthPicker requires a valid YYYY-MM value.");
  }
  const selectedYear = Number(value.slice(0, 4));
  const selectedMonth = Number(value.slice(5));
  const [year, setYear] = useState(selectedYear);
  const [open, setOpen] = useState(false);
  const months = useRef<(HTMLElement | null)[]>([]);
  const select = (next: string) => {
    if (next !== value) onValueChange(next);
    setOpen(false);
  };

  return (
    <>
      {name && <input type="hidden" name={name} value={value} />}
      <Popover.Root
        open={open}
        onOpenChange={(next) => {
          if (next) setYear(selectedYear);
          setOpen(next);
        }}
      >
        <SchoolGlassField className="school-month-field">
          <Popover.Trigger
            id={id}
            className="school-month-trigger"
            render={
              <Button variant="ghost" iconEnd={<CalendarDays />}>
                {selectedYear}年{selectedMonth}月
              </Button>
            }
          />
        </SchoolGlassField>
        <Popover.Popup className="school-month-popup" align="start">
          <header className="school-month-heading">
            <Button aria-label="上一年" disabled={year === 1} variant="ghost" icon={<ChevronLeft />} onClick={() => setYear(year - 1)} />
            <Popover.Title className="mu-label">
              <span className="mu-visually-hidden">选择月份 </span>
              {year}年
            </Popover.Title>
            <Button
              aria-label="下一年"
              disabled={year === 9999}
              variant="ghost"
              icon={<ChevronRight />}
              onClick={() => setYear(year + 1)}
            />
          </header>
          <div
            className="school-month-options"
            role="group"
            aria-label={`${year}年月份`}
            onKeyDown={(event) => {
              const index = months.current.indexOf(event.target as HTMLButtonElement);
              if (index < 0) return;
              let next: number;
              switch (event.key) {
                case "ArrowRight":
                  next = index + 1;
                  break;
                case "ArrowLeft":
                  next = index - 1;
                  break;
                case "ArrowDown":
                  next = index + 4;
                  break;
                case "ArrowUp":
                  next = index - 4;
                  break;
                case "Home":
                  next = 0;
                  break;
                case "End":
                  next = 11;
                  break;
                default:
                  return;
              }
              event.preventDefault();
              months.current[Math.max(0, Math.min(11, next))]?.focus();
            }}
          >
            {Array.from({ length: 12 }, (_, index) => (
              <Button
                key={index}
                ref={(node) => {
                  months.current[index] = node;
                }}
                variant="ghost"
                aria-pressed={year === selectedYear && index + 1 === selectedMonth}
                onClick={() => select(`${String(year).padStart(4, "0")}-${String(index + 1).padStart(2, "0")}`)}
              >
                {index + 1}月
              </Button>
            ))}
          </div>
          <footer className="school-month-footer">
            <Button
              variant="ghost"
              onClick={() => select(new Intl.DateTimeFormat("sv-SE", { timeZone: "Asia/Shanghai" }).format(new Date()).slice(0, 7))}
            >
              本月
            </Button>
          </footer>
        </Popover.Popup>
      </Popover.Root>
    </>
  );
}
