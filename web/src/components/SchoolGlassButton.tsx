import { Button } from "@usememos/ui";
import type { ComponentProps, CSSProperties } from "react";

import { GlassLayer } from "@/components/liquid-glass/glass-layer";
import { FIELD_OPTICS, FIELD_TINT } from "@/components/school-field-glass";
import { cn } from "@/lib/utils";

/**
 * A school button wearing the same material as the cards, the fields and the selects.
 *
 * The design system's `Button` wraps what it is given in its own `<span>`, so the glass cannot live
 * inside it: the host is a span around the button, the layer is that span's first child, and the
 * button loses its own fill once the glass has drawn (volunteer-buttons.css).
 *
 * The one action a view exists for keeps its colour, but as a tint in the same glass rather than a
 * block of paint: it is the card's material with the accent mixed into it, so it still reads as the
 * action of the view without punching a hole in the page.
 */
export function SchoolGlassButton({ children, className, variant, ...rest }: ComponentProps<typeof Button>) {
  const strong = variant === "primary" || variant === "danger";
  const tone = variant === "primary" ? "var(--mu-primary)" : "var(--mu-danger)";
  return (
    <span
      data-glass-host=""
      className={cn(
        "school-glass-button relative isolate inline-flex max-w-full rounded-full align-middle",
        strong && "school-glass-button-strong",
        className,
      )}
      style={strong ? ({ "--glass-tint": tone } as CSSProperties) : undefined}
    >
      <GlassLayer material="clear" tint={strong ? 0.34 : FIELD_TINT} optics={FIELD_OPTICS} />
      <Button variant={variant} {...rest}>
        {children}
      </Button>
    </span>
  );
}
