import { Button } from "@usememos/ui";
import type { ComponentProps } from "react";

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
 * The one action a view exists for is not a different material: a row of buttons is one row of
 * glass, and the action is told apart by a heavier label, not by a second kind of glass beside it.
 *
 * `live`: the particle field behind the page runs on its own, and still glass only takes a new
 * picture when the glass itself moves — left still, a button would hold the frame it was painted
 * with. A button reads the page again every frame instead.
 */
/** A button's glass: the field's, with a soft shadow of its own. */
const BUTTON_OPTICS = { ...FIELD_OPTICS, shadow: 0.35 };

export function SchoolGlassButton({ children, className, variant, ...rest }: ComponentProps<typeof Button>) {
  const strong = variant === "primary" || variant === "danger";
  return (
    <span
      data-glass-host=""
      className={cn("school-glass-button relative isolate inline-flex max-w-full rounded-full align-middle", className)}
    >
      <GlassLayer material="clear" tint={FIELD_TINT} optics={BUTTON_OPTICS} live />
      <Button variant={variant} className={strong ? "font-semibold" : undefined} {...rest}>
        {children}
      </Button>
    </span>
  );
}
