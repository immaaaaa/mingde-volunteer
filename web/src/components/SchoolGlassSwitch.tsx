"use client";

import { type PointerEvent, useRef } from "react";
import { drawTrack, scaleOptics } from "@/components/liquid-glass/controls/glass/draw";
import { PRESS, pressedLens, type Spring, saturate, sliderOptics, stepSpring } from "@/components/liquid-glass/controls/glass/physics";
import { useGlassCanvas } from "@/components/liquid-glass/controls/glass/useGlassCanvas";

/**
 * The liquid-glass switch, drawn by the kit's control renderer (components/liquid-glass/controls).
 * The behaviour is a plain button with `role="switch"`: click, Space and Enter toggle it, and the
 * knob can be dragged or flicked. (The kit's own control takes its behaviour from UI SDK, which
 * this app does not carry.)
 */
export type SchoolGlassSwitchProps = {
  checked: boolean;
  onChange: (checked: boolean) => void;
  /** The accessible name. */
  "aria-label": string;
  /** Colour of the track while on: a hex, rgb() or named colour, not a CSS variable. Defaults to the kit's blue. */
  color?: string;
  size?: "sm" | "md" | "lg";
  disabled?: boolean;
  className?: string;
};

// Design units: a 60-unit-tall track with a 51-unit frosted knob (iOS proportions).
const TRACK = { w: 137, h: 60 };
const KNOB = { w: 81, h: 51 };
const PAD = (TRACK.h - KNOB.h) / 2;
const MARGIN = { x: 60, top: 50, bottom: 130 };
const heights = { sm: 22, md: 28, lg: 36 };
/** A flick: let go while the knob still moves at least `speed` px per ms (over the last `window` ms), and it goes the way it was flicked. */
const FLICK = { speed: 0.11, window: 80 };
const FOCUS_RING = "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#3291FF]";

export function SchoolGlassSwitch({
  checked,
  onChange,
  color,
  size = "sm",
  disabled = false,
  className = "",
  ...aria
}: SchoolGlassSwitchProps) {
  const unit = heights[size] / TRACK.h;
  const w = TRACK.w * unit;
  const h = TRACK.h * unit;
  const travel = TRACK.w - KNOB.w - PAD * 2;

  const sim = useRef({
    pos: { x: checked ? 1 : 0, v: 0 } as Spring,
    press: { x: 0, v: 0 } as Spring,
    pressed: false,
    dragPos: null as number | null,
  });
  // One pointer at a time (a second finger changes nothing), and where it has been lately: a flick toggles whatever the knob's place.
  const drag = useRef<{ id: number; startX: number; startPos: number; moved: boolean; trail: { x: number; t: number }[] } | null>(null);

  const { canvasRef } = useGlassCanvas({
    width: (TRACK.w + MARGIN.x * 2) * unit,
    height: (TRACK.h + MARGIN.top + MARGIN.bottom) * unit,
    unit,
    cursorLight: true,
    step(dt, reduced) {
      const s = sim.current;
      const target = s.dragPos ?? (checked ? 1 : 0);
      if (reduced) {
        s.pos = { x: target, v: 0 };
        s.press = { x: s.pressed ? 1 : 0, v: 0 };
        return false;
      }
      // The knob swells into the clear lens while it crosses the track, then settles.
      const travelling = s.dragPos === null && Math.abs(s.pos.x - target) > 0.08;
      const a = s.dragPos !== null ? stepSpring(s.pos, target, 40, 1, dt) : stepSpring(s.pos, target, 15, 0.7, dt);
      const b = stepSpring(s.press, s.pressed || travelling ? 1 : 0, PRESS.omega, PRESS.zeta, dt);
      return a || b;
    },
    draw(bg, _fg, tokens) {
      const s = sim.current;
      drawTrack(bg, {
        x: MARGIN.x * unit,
        y: (MARGIN.top + TRACK.h / 2) * unit,
        length: w,
        height: h,
        fillEnd: (MARGIN.x + TRACK.w) * unit,
        track: tokens.track,
        accent: color ?? tokens.accent,
        fillOpacity: saturate(s.pos.x),
      });
      const k = (KNOB.h * 1.55) / 120;
      const o = { ...scaleOptics(sliderOptics, k), refraction: 26, cornerRadius: 999 };
      const lens = pressedLens(s.press.x, KNOB, { w: KNOB.w * 1.55, h: KNOB.h * 1.55 }, 1, o);
      return {
        ...lens,
        x: MARGIN.x + PAD + KNOB.w / 2 + s.pos.x * travel,
        y: MARGIN.top + TRACK.h / 2,
        stretchX: 1,
        stretchY: 1,
        shiftX: 0,
        // The resting knob stays a white pill in both themes.
        frostCenter: "#ffffff",
        frostEdge: "#e9ebef",
      };
    },
  });

  // A drag has already decided; the click that follows it must not toggle again.
  const decided = useRef(false);
  const localX = (e: PointerEvent<HTMLButtonElement>) => e.clientX - e.currentTarget.getBoundingClientRect().left;
  const onPointerDown = (e: PointerEvent<HTMLButtonElement>) => {
    if (disabled || e.button !== 0 || drag.current) return;
    e.currentTarget.setPointerCapture(e.pointerId);
    sim.current.pressed = true;
    drag.current = {
      id: e.pointerId,
      startX: localX(e),
      startPos: checked ? 1 : 0,
      moved: false,
      trail: [{ x: localX(e), t: e.timeStamp }],
    };
  };
  const onPointerMove = (e: PointerEvent<HTMLButtonElement>) => {
    const d = drag.current;
    if (!d || e.pointerId !== d.id) return;
    d.trail.push({ x: localX(e), t: e.timeStamp });
    while (d.trail.length > 2 && e.timeStamp - d.trail[0].t > FLICK.window) d.trail.shift();
    const dx = localX(e) - d.startX;
    if (!d.moved && Math.abs(dx) < 3) return;
    d.moved = true;
    sim.current.dragPos = saturate(d.startPos + dx / (travel * unit));
  };
  const onPointerUp = (e: PointerEvent<HTMLButtonElement>) => {
    const d = drag.current;
    if (d && e.pointerId !== d.id) return;
    drag.current = null;
    const s = sim.current;
    s.pressed = false;
    if (!d) return;
    // Taken by the browser (a scroll, a system gesture): nothing is toggled.
    if (e.type === "pointercancel") {
      s.dragPos = null;
      return;
    }
    const first = d.trail[0];
    const span = e.timeStamp - first.t;
    const speed = span > 0 && span <= FLICK.window * 2 ? (localX(e) - first.x) / span : 0;
    const at = s.dragPos ?? 0;
    s.dragPos = null;
    if (d.moved) {
      decided.current = true;
      onChange(Math.abs(speed) >= FLICK.speed ? speed > 0 : at > 0.5);
    }
  };

  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={aria["aria-label"]}
      disabled={disabled}
      onClick={() => {
        // A drag has already decided; only a plain click toggles.
        if (decided.current) {
          decided.current = false;
          return;
        }
        onChange(!checked);
      }}
      onPointerDown={onPointerDown}
      onPointerMove={onPointerMove}
      onPointerUp={onPointerUp}
      onPointerCancel={onPointerUp}
      className={`relative shrink-0 cursor-pointer touch-none rounded-full disabled:cursor-not-allowed disabled:opacity-40 ${FOCUS_RING} ${className}`}
      style={{ width: w, height: h }}
    >
      <canvas
        ref={canvasRef}
        aria-hidden="true"
        className="pointer-events-none absolute"
        style={{
          left: -MARGIN.x * unit,
          top: -MARGIN.top * unit,
          width: (TRACK.w + MARGIN.x * 2) * unit,
          height: (TRACK.h + MARGIN.top + MARGIN.bottom) * unit,
        }}
      />
    </button>
  );
}

export default SchoolGlassSwitch;
