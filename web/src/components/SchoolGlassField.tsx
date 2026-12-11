import type { ReactNode } from "react";
import { SchoolGlass } from "@/components/SchoolGlass";
import { FIELD_OPTICS, FIELD_TINT } from "@/components/school-field-glass";

/**
 * The glass of a school field: a search box, a dropdown, a month picker. The wrapper is the host,
 * so the engine draws the pill and whatever is inside keeps only its text, its icon and its height
 * (see pages/volunteer-search.css). Tint and hairline come from school-field-glass.ts, which the
 * select triggers are matched to as well, so a filter row is one material.
 */
export function SchoolGlassField({ children, className = "" }: { children: ReactNode; className?: string }) {
  return (
    <div data-glass-host className={`school-glass-field ${className}`}>
      <SchoolGlass tint={FIELD_TINT} optics={FIELD_OPTICS} />
      {children}
    </div>
  );
}
