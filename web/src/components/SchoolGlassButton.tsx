import { Button } from "@usememos/ui";
import type { ComponentProps } from "react";

import { GlassLayer } from "@/components/liquid-glass/glass-layer";
import { GLASS_TONE } from "@/components/school-glass-palette";
import { useStaticGlass } from "@/contexts/StaticGlass";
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
/**
 * A button's glass is the card's, to the number: a control is not a whiter thing lying on the page,
 * it is the same material as what it sits on, told apart by its hairline and its label. `swell` is
 * off for the same reason — the kit lights a swelling glass with the flash of a press, which read
 * as the pill turning white under the pointer.
 */
const BUTTON_OPTICS = {
  pointerLight: false,
  cursorLight: false,
  borderColor: GLASS_TONE.light.lineColor,
  borderAlpha: 0.05,
  borderWidth: 0.5,
  shadow: 0.18,
  dark: {
    tintColor: "#2e2e2e",
    tint: 0.6,
    borderColor: GLASS_TONE.dark.lineColor,
    borderAlpha: 0.14,
  },
};

export function SchoolGlassButton({ children, className, variant, ...rest }: ComponentProps<typeof Button>) {
  const lightweight = useStaticGlass();
  const strong = variant === "primary" || variant === "danger";
  return (
    <span
      data-glass-host=""
      className={cn("school-glass-button relative isolate inline-flex max-w-full rounded-full align-middle", className)}
    >
      {!lightweight && <GlassLayer material="clear" tint={GLASS_TONE.light.cover} optics={BUTTON_OPTICS} swell={false} live />}
      <Button variant={variant} className={strong ? "font-semibold" : undefined} {...rest}>
        {children}
      </Button>
    </span>
  );
}
