import type { GlassOptics } from "@/components/liquid-glass/glass-layer";

/**
 * The look of one field on the school's pages: a search box, a dropdown, a month picker. Every one
 * of them is the same glass at the same tint, so a row of controls reads as one row and not as
 * three materials.
 *
 * The select triggers beside them are painted by the kit's own `CARD` — white 0.6 on a light page,
 * black 0.6 on a dark one, with a 0.08 / 0.12 hairline — so a field asks for the same numbers
 * rather than taking a card's (a card is black 0.32 on a dark page, which reads lighter).
 */
export const FIELD_TINT = 0.6;

export const FIELD_OPTICS: GlassOptics = {
  borderColor: "#000000",
  borderAlpha: 0.08,
  borderWidth: 0.6,
  dark: { tint: FIELD_TINT, tintColor: "#000000", borderColor: "#ffffff", borderAlpha: 0.12 },
};
