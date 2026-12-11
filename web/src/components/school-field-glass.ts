import type { GlassOptics } from "@/components/liquid-glass/glass-layer";
import { GLASS_TONE_FIELD } from "@/components/school-glass-palette";

/**
 * The look of one field on the school's pages: a search box, a dropdown, a month picker. Every one
 * of them is the same glass at the same tint, so a row of controls reads as one row and not as
 * three materials.
 *
 * The numbers come from `school-glass-palette.ts`, which is the one place the school's glass is
 * tuned: a field sits a little under its card on the dark page, and takes a slightly stronger
 * hairline than the card so it still reads on top of one.
 */
export const FIELD_TINT = GLASS_TONE_FIELD.light.cover;

export const FIELD_OPTICS: GlassOptics = {
  borderColor: GLASS_TONE_FIELD.light.lineColor,
  borderAlpha: GLASS_TONE_FIELD.light.lineAlpha,
  borderWidth: 0.6,
  dark: {
    tint: GLASS_TONE_FIELD.dark.cover,
    tintColor: GLASS_TONE_FIELD.dark.tintColor,
    borderColor: GLASS_TONE_FIELD.dark.lineColor,
    borderAlpha: GLASS_TONE_FIELD.dark.lineAlpha,
  },
};
