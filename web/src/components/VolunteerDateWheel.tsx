// Adapted from GlassDateReel by Bilal Abdullah Gürşen (MIT, see VolunteerDateWheel.LICENSE).
import { type PointerEvent, useLayoutEffect, useRef } from "react";
import { rubberBand } from "@/components/liquid-glass/engine";

const angle = Math.PI / 9;
const radius = 3.36 * 36;
const rowHeight = 42;
const slots = Array.from({ length: 11 }, (_, i) => i);
const mod = (n: number, size: number) => ((n % size) + size) % size;

interface Props {
  unit: string;
  options?: number[];
  value: number;
  min: number;
  max: number;
  step: number;
  onSelect: (value: number) => void;
}

export default function VolunteerDateWheel({ unit, value, min, max, step, options, onSelect }: Props) {
  const root = useRef<HTMLDivElement>(null);
  const count = options ? options.length : Math.floor((max - min) / step) + 1;
  const cyclic = unit !== "年";
  const index = options ? options.indexOf(value) : (value - min) / step;
  const at = (i: number) => (options ? options[i] : min + i * step);
  const position = useRef(index);
  const frame = useRef(0);
  const drag = useRef<{ pointer: number; start: number; pos: number; samples: { time: number; y: number }[]; moved: number } | null>(null);
  const digits = useRef({ at: 0, text: "" });
  const clamp = (n: number) => Math.min(count - 1, Math.max(0, n));
  const format = (n: number) => String(n).padStart(2, "0") + unit;
  const draw = (pos: number) => {
    position.current = pos;
    const el = root.current;
    if (!el) return;
    const center = Math.round(pos);
    for (let offset = -5; offset <= 5; offset++) {
      const i = center + offset;
      const theta = (i - pos) * angle;
      const cos = Math.cos(theta);
      const scale = 4 / (5 - cos);
      const visible = cos > 0 && (cyclic || i === clamp(i));
      const label = visible ? format(at(mod(i, count))) : "";
      const transform = visible ? `translate3d(0,${(radius * Math.sin(theta)).toFixed(2)}px,0) scale(${scale},${scale * cos})` : "scale(0)";
      for (const layer of el.children) {
        const item = layer.children[mod(i, slots.length)] as HTMLElement;
        if (item.textContent !== label) item.textContent = label;
        item.style.transform = transform;
        item.style.opacity = visible ? (layer === el.firstElementChild ? String(cos ** 1.5) : "1") : "0";
      }
    }
  };
  function land(raw: number) {
    const target = cyclic ? Math.round(raw) : clamp(Math.round(raw));
    onSelect(at(mod(target, count)));
    animate(target);
  }
  function animate(target: number) {
    cancelAnimationFrame(frame.current);
    const from = position.current;
    if (from === target || window.matchMedia?.("(prefers-reduced-motion: reduce)").matches) {
      draw(target);
      return;
    }
    const start = performance.now();
    const duration = Math.min(390, 165 + Math.abs(target - from) * 32);
    const tick = (now: number) => {
      const progress = Math.min(1, Math.max(0, (now - start) / duration));
      draw(target + (from - target) * (1 - progress) ** 3);
      if (progress < 1) frame.current = requestAnimationFrame(tick);
    };
    frame.current = requestAnimationFrame(tick);
  }
  // A new month can shorten the day column. Keep a rotating wheel on the nearest revolution.
  useLayoutEffect(() => {
    const target = cyclic ? index + Math.round((position.current - index) / count) * count : index;
    animate(target);
    return () => cancelAnimationFrame(frame.current);
  }, [index, count, min, step]);
  useLayoutEffect(() => {
    const el = root.current;
    if (!el) return;
    let carry = 0;
    function wheel(event: WheelEvent) {
      if (event.ctrlKey) return;
      event.preventDefault();
      carry += event.deltaY * (event.deltaMode === 1 ? 16 : event.deltaMode === 2 ? 240 : 1);
      const by = Math.sign(carry) * Math.round(Math.abs(carry) / 60);
      if (by) {
        carry = 0;
        land(index + by);
      }
    }
    el.addEventListener("wheel", wheel, { passive: false });
    return () => el.removeEventListener("wheel", wheel);
  }, [index, count, min, step, onSelect]);
  function finish(e: PointerEvent<HTMLDivElement>) {
    const d = drag.current;
    if (!d || e.pointerId !== d.pointer) return;
    drag.current = null;
    if (e.type === "pointercancel") {
      animate(index);
      return;
    }
    if (d.moved < 4) {
      const box = e.currentTarget.getBoundingClientRect();
      const y = (e.clientY - box.top - box.height / 2) / radius;
      land(position.current + Math.asin(Math.max(-1, Math.min(1, y))) / angle);
      return;
    }
    const now = performance.now();
    const first = d.samples.find((s) => now - s.time < 60);
    const velocity = first ? ((first.y - e.clientY) * 1000) / (rowHeight * Math.max(16, now - first.time)) : 0;
    land(position.current + Math.max(-8, Math.min(8, velocity / 3)));
  }
  return (
    <div
      ref={root}
      className="school-reel-column"
      role="spinbutton"
      tabIndex={0}
      aria-label={unit}
      aria-valuemin={at(0)}
      aria-valuemax={at(count - 1)}
      aria-valuenow={value}
      aria-valuetext={format(value)}
      onKeyDown={(e) => {
        const moves: Record<string, number> = { ArrowUp: -1, ArrowDown: 1, PageUp: -5, PageDown: 5, Home: -index, End: count - 1 - index };
        if (Object.hasOwn(moves, e.key)) {
          e.preventDefault();
          land(index + moves[e.key]);
          return;
        }
        if (!/^\d$/.test(e.key)) return;
        e.preventDefault();
        const now = performance.now();
        const text = (now - digits.current.at < 1000 ? digits.current.text : "") + e.key;
        digits.current = { at: now, text: text.length >= (unit === "年" ? 4 : 2) ? "" : text };
        const n = Number(text);
        if (unit === "年" && text.length < 4) return;
        const to = options ? options.indexOf(n) : (n - min) / step;
        if (to >= 0 && to < count && Number.isInteger(to)) land(to);
      }}
      onPointerDown={(e) => {
        if (e.button !== 0 || !e.isPrimary) return;
        e.preventDefault();
        e.currentTarget.focus({ preventScroll: true });
        e.currentTarget.setPointerCapture(e.pointerId);
        cancelAnimationFrame(frame.current);
        drag.current = {
          pointer: e.pointerId,
          start: e.clientY,
          pos: position.current,
          moved: 0,
          samples: [{ time: performance.now(), y: e.clientY }],
        };
      }}
      onPointerMove={(e) => {
        const d = drag.current;
        if (!d || e.pointerId !== d.pointer) return;
        d.moved = Math.max(d.moved, Math.abs(e.clientY - d.start));
        d.samples.push({ time: performance.now(), y: e.clientY });
        if (d.samples.length > 8) d.samples.shift();
        const raw = d.pos + (d.start - e.clientY) / rowHeight;
        const edge = clamp(raw);
        draw(cyclic ? raw : edge + rubberBand(raw - edge, 3, 0.5));
      }}
      onPointerUp={finish}
      onPointerCancel={finish}
    >
      <div aria-hidden="true">
        {slots.map((i) => (
          <span key={i} />
        ))}
      </div>
      <div aria-hidden="true">
        {slots.map((i) => (
          <span key={i} />
        ))}
      </div>
    </div>
  );
}
