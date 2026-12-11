import { Button, Popover } from "@usememos/ui";
import { CalendarRange, ChevronLeft, ChevronRight } from "lucide-react";
import { useRef, useState } from "react";
import "./volunteer-effects/VolunteerMonthPicker.css";

const pageStart = (year: number) => Math.floor((year - 1) / 12) * 12 + 1;

export default function VolunteerYearPicker({
  id,
  value,
  onValueChange,
}: {
  id: string;
  value: string;
  onValueChange: (value: string) => void;
}) {
  if (!/^[1-9][0-9]{0,3}$/.test(value)) throw new Error("VolunteerYearPicker requires a year from 1 to 9999.");
  const selected = Number(value);
  const [start, setStart] = useState(() => pageStart(selected));
  const [open, setOpen] = useState(false);
  const cells = useRef<(HTMLElement | null)[]>([]);
  const end = Math.min(9999, start + 11);
  const select = (year: string) => {
    if (year !== value) onValueChange(year);
    setOpen(false);
  };

  return (
    <Popover.Root
      open={open}
      onOpenChange={(next) => {
        if (next) setStart(pageStart(selected));
        setOpen(next);
      }}
    >
      <Popover.Trigger id={id} className="school-month-trigger" render={<Button iconEnd={<CalendarRange />}>{value}年</Button>} />
      <Popover.Popup className="school-month-popup" align="start">
        <header className="school-month-heading">
          <Button
            variant="ghost"
            icon={<ChevronLeft />}
            aria-label="前十二年"
            disabled={start === 1}
            onClick={() => setStart(start - 12)}
          />
          <Popover.Title className="mu-label">
            <span className="mu-visually-hidden">选择年份 </span>
            {start}—{end}
          </Popover.Title>
          <Button
            variant="ghost"
            icon={<ChevronRight />}
            aria-label="后十二年"
            disabled={end === 9999}
            onClick={() => setStart(start + 12)}
          />
        </header>
        <div
          className="school-month-options"
          role="group"
          aria-label="年份选项"
          onKeyDown={(event) => {
            const index = cells.current.indexOf(event.target as HTMLElement);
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
                next = end - start;
                break;
              default:
                return;
            }
            event.preventDefault();
            cells.current[Math.max(0, Math.min(end - start, next))]?.focus();
          }}
        >
          {Array.from({ length: end - start + 1 }, (_, index) => (
            <Button
              key={start + index}
              ref={(node) => {
                cells.current[index] = node;
              }}
              variant="ghost"
              aria-pressed={start + index === selected}
              onClick={() => select(String(start + index))}
            >
              {start + index}
            </Button>
          ))}
        </div>
        <footer className="school-month-footer">
          <Button
            variant="ghost"
            onClick={() => select(new Intl.DateTimeFormat("en", { timeZone: "Asia/Shanghai", year: "numeric" }).format(new Date()))}
          >
            今年
          </Button>
        </footer>
      </Popover.Popup>
    </Popover.Root>
  );
}
