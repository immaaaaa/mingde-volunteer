import type { ReactNode } from "react";
import type { GlassOptics } from "@/components/liquid-glass/glass-layer";
import { SchoolGlass } from "@/components/SchoolGlass";

/**
 * A hairline round the field, so a search box reads on a card of the same glass (a card is 0.32
 * dark tint over a dark page and 0.55 over a light one, which is what the field would disappear
 * into). Light glass takes a faint black edge, dark glass a white one, as a card's own does.
 */
const FIELD_OPTICS: GlassOptics = {
  borderColor: "#000000",
  borderAlpha: 0.14,
  borderWidth: 0.95,
  dark: { borderColor: "#ffffff", borderAlpha: 0.26 },
};

/**
 * The glass of a school field: a search box, a text box. The wrapper is the host, so the engine
 * draws the pill and the `Input` inside it keeps only its text, its icon and its height (see
 * pages/volunteer-search.css). Cards are frosted at 0.55; a field sits lighter, 0.35, so what is
 * behind it still reads through.
 */
export function SchoolGlassField({ children, className = "" }: { children: ReactNode; className?: string }) {
  return (
    <div data-glass-host className={`school-glass-field ${className}`}>
      <SchoolGlass tint={0.35} optics={FIELD_OPTICS} />
      {children}
    </div>
  );
}
