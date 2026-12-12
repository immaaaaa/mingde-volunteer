import { Dialog } from "@base-ui/react/dialog";
import { Button } from "@usememos/ui";
import { CalendarDays, CalendarRange, Clock } from "lucide-react";
import { type ComponentProps, useState } from "react";
import { SchoolGlassField } from "@/components/SchoolGlassField";
import VolunteerDateWheel from "@/components/VolunteerDateWheel";
import "./volunteer-effects/VolunteerMonthPicker.css";

type Mode = "datetime-local" | "date" | "time" | "month" | "year";
type Props = Omit<ComponentProps<"input">, "type" | "value" | "onChange" | "min" | "max"> & {
  type: Mode;
  years?: number[];
  value: string;
  min?: string;
  max?: string;
  onValueChange: (value: string) => void;
};
const titles = { "datetime-local": "选择日期和时间", date: "选择日期", time: "选择时间", month: "选择月份", year: "选择年份" };
const units = ["年", "月", "日", "时", "分"];
const pad = (n: number) => String(n).padStart(2, "0");
function encode(type: Mode, parts: number[]) {
  const [y, m, d, h, i] = parts;
  const year = String(y).padStart(4, "0");
  const month = year + "-" + pad(m);
  const date = month + "-" + pad(d);
  const time = pad(h) + ":" + pad(i);
  return { year: String(y), month, date, time, "datetime-local": date + "T" + time }[type];
}
function beijingNow(step: number) {
  const now = new Date(Date.now() + 8 * 3600000);
  now.setUTCMinutes(Math.round(now.getUTCMinutes() / step) * step);
  return [now.getUTCFullYear(), now.getUTCMonth() + 1, now.getUTCDate(), now.getUTCHours(), now.getUTCMinutes()];
}
function split(type: Mode, value: string, step: number) {
  const parts = beijingNow(step);
  if (value) {
    const fields = value.split(/[-T:]/).map(Number);
    parts.splice(type === "time" ? 3 : 0, fields.length, ...fields);
  }
  return parts;
}
function monthLength(year: number, month: number) {
  const date = new Date(0);
  date.setUTCFullYear(year, month, 0);
  return date.getUTCDate();
}

export default function VolunteerDateInput({ type, value, min, max, years, onValueChange, ...props }: Props) {
  const [anchor, setAnchor] = useState<HTMLElement | null>(null);
  const [shown, setShown] = useState(false);
  const [parts, setParts] = useState<number[]>([]);
  const period = type === "month" || type === "year";
  const step = Number(props.step) === 300 && (!value || Number(value.slice(-2)) % 5 === 0) ? 5 : 1;
  function open(el: HTMLElement) {
    let initial = value || encode(type, beijingNow(step));
    if (min && initial < min) initial = min;
    if (max && initial > max) initial = max;
    setParts(split(type, initial, step));
    setAnchor(el);
    setShown(true);
  }
  function confirm(next: string) {
    setShown(false);
    if (next !== value) onValueChange(next);
  }
  const columns = { year: [0], month: [0, 1], date: [0, 1, 2], time: [3, 4], "datetime-local": [0, 1, 2, 3, 4] }[type];
  const bounds = parts.length
    ? [
        [min ? Number(min.slice(0, 4)) : 1, max ? Number(max.slice(0, 4)) : 9999],
        [1, 12],
        [1, monthLength(parts[0], parts[1])],
        [0, 23],
        [0, 59],
      ]
    : [];
  const draft = parts.length ? encode(type, parts) : "";
  const invalid = (min && draft < min) || (max && draft > max);
  const rect = anchor?.getBoundingClientRect();
  const width = columns.length === 5 ? 380 : 300;
  const periodButton = period && (
    <Button
      type="button"
      id={props.id}
      className="school-month-trigger"
      variant={type === "month" ? "ghost" : "neutral"}
      iconEnd={type === "month" ? <CalendarDays /> : <CalendarRange />}
      onClick={(e) => open(e.currentTarget)}
      aria-haspopup="dialog"
      aria-expanded={shown}
    >
      {Number(value.split("-")[0])}年{type === "month" && Number(value.slice(5)) + "月"}
    </Button>
  );
  return (
    <>
      {period ? (
        <>
          {props.name && <input name={props.name} type="hidden" value={value} />}
          {type === "month" ? <SchoolGlassField className="school-month-field">{periodButton}</SchoolGlassField> : periodButton}
        </>
      ) : (
        <span className="school-reel-input" data-display={value.replaceAll("-", "/").replace("T", " ")}>
          <input
            {...props}
            type={type}
            value={value}
            min={min}
            max={max}
            data-reel-field=""
            aria-haspopup="dialog"
            aria-expanded={shown}
            onChange={(e) => onValueChange(e.target.value)}
            onClick={(e) => {
              e.preventDefault();
              open(e.currentTarget);
            }}
            onKeyDown={(e) => {
              if (e.key === " " || e.key === "Enter" || (e.altKey && e.key === "ArrowDown")) {
                e.preventDefault();
                open(e.currentTarget);
              }
            }}
          />
          {type === "time" ? <Clock className="mu-icon" aria-hidden="true" /> : <CalendarDays className="mu-icon" aria-hidden="true" />}
        </span>
      )}
      {anchor && (
        <Dialog.Root
          onOpenChangeComplete={(open) => {
            if (!open) setAnchor(null);
          }}
          open={shown}
          onOpenChange={(next) => {
            if (!next) setShown(false);
          }}
        >
          <Dialog.Portal>
            <Dialog.Backdrop className="school-reel-shade" />
            <Dialog.Popup
              className="school-reel-popup"
              data-glass-skip=""
              finalFocus={() => anchor}
              style={
                rect
                  ? {
                      width,
                      left: Math.max(12, Math.min(rect.left, window.innerWidth - width - 12)),
                      top: rect.bottom + 352 < window.innerHeight ? rect.bottom + 6 : Math.max(8, rect.top - 352),
                    }
                  : undefined
              }
            >
              <Dialog.Title className="mu-label">{titles[type]}</Dialog.Title>
              <div className="school-reel-row">
                {columns.map((i) => (
                  <VolunteerDateWheel
                    key={i}
                    unit={units[i]}
                    options={i === 0 ? years : undefined}
                    min={bounds[i][0]}
                    max={bounds[i][1]}
                    value={parts[i]}
                    step={i === 4 ? step : 1}
                    onSelect={(n) =>
                      setParts((prev) => {
                        const next = prev.slice();
                        next[i] = n;
                        if (i < 2) next[2] = Math.min(next[2], monthLength(next[0], next[1]));
                        return next;
                      })
                    }
                  />
                ))}
              </div>
              {invalid && (
                <p className="mu-caption" role="alert">
                  {min && draft < min ? "不得早于 " + min : "不得晚于 " + max}
                </p>
              )}
              <footer>
                <Button type="button" variant="ghost" onClick={() => setShown(false)}>
                  取消
                </Button>
                {period && (
                  <Button type="button" variant="ghost" onClick={() => confirm(encode(type, beijingNow(1)))}>
                    {type === "month" ? "本月" : "今年"}
                  </Button>
                )}
                <Button type="button" variant="primary" disabled={!!invalid} onClick={() => confirm(draft)}>
                  确定
                </Button>
              </footer>
            </Dialog.Popup>
          </Dialog.Portal>
        </Dialog.Root>
      )}
    </>
  );
}
