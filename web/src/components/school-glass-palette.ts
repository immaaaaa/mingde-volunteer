/**
 * One palette for every piece of liquid glass on the school's pages: cards, buttons, dropdown
 * triggers, search fields, the popup of a select and the login panel.
 *
 * The rule is that glass is a lift off the page it lies on, never a hole in it. On the light page
 * the lift is white mixed into white; on the near-black dark page it is a mid grey mixed in, so a
 * card, a button and the field inside it land within a few levels of each other instead of a black
 * panel on a black page. The kit calls a glass dark when its tint colour is dark, so the dark page
 * keeps a grey tint colour — the lift comes from how much of it covers the page, not from painting
 * the glass white.
 *
 * `cover` is how much of the tint colour the material mixes in (the kit's `tint`); `line` is the
 * hairline at the rim, which is what still separates a field from the card it lies on when both are
 * the same glass.
 */
export interface GlassTone {
  /** What the glass mixes into the page. */
  tintColor: string;
  /** How much of it: 0 leaves the page alone, 1 covers it. */
  cover: number;
  lineColor: string;
  lineAlpha: number;
}

/** A card: the reference the rest of the glass is tuned against. */
export const GLASS_TONE: { light: GlassTone; dark: GlassTone } = {
  light: { tintColor: "#ffffff", cover: 0.5, lineColor: "#000000", lineAlpha: 0.07 },
  dark: { tintColor: "#4d4d4d", cover: 0.5, lineColor: "#ffffff", lineAlpha: 0.15 },
};

/** A control inside a card: a shade under the card on the dark page, and a stronger hairline. */
export const GLASS_TONE_FIELD: { light: GlassTone; dark: GlassTone } = {
  light: { tintColor: "#ffffff", cover: 0.42, lineColor: "#000000", lineAlpha: 0.08 },
  dark: { tintColor: "#3d3d3d", cover: 0.45, lineColor: "#ffffff", lineAlpha: 0.18 },
};

/** A surface that opens over the page (a select's list): the card's lift, a shade stronger. */
export const GLASS_TONE_SURFACE: { light: GlassTone; dark: GlassTone } = {
  light: { tintColor: "#ffffff", cover: 0.58, lineColor: "#000000", lineAlpha: 0.07 },
  dark: { tintColor: "#5c5c5c", cover: 0.5, lineColor: "#ffffff", lineAlpha: 0.2 },
};
