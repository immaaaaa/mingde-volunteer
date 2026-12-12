import { useEffect, useState } from "react";
import { GlassLayer, type GlassOptics } from "@/components/liquid-glass/glass-layer";
import { GLASS_TONE } from "@/components/school-glass-palette";

import { useStaticGlass } from "@/contexts/StaticGlass";

// A school card's glass. The numbers are CARD_OPTICS and DARK in
// components/liquid-glass/glass-card.tsx, repeated here because GlassCard renders a div and the
// school cards are sections, articles, forms and definition lists. Keep them in step.
const CARD_OPTICS: GlassOptics = {
  bendMode: "radial",
  borderColor: "#000000",
  borderAlpha: 0,
  borderWidth: 0.95,
  outlineColor: "#000000",
  outlineAlpha: 0,
  outlineWidth: 0.1,
  frostMix: 1,
  frostEdge: 1,
  saturation: 1.5,
  refraction: 1,
  bendDepth: 0.7,
  bendCurve: 12,
  dispersion: 0,
  magnify: 0,
  light: 0,
  cursorLight: false,
  shadow: 0,
  dark: {
    tintColor: GLASS_TONE.dark.tintColor,
    tint: GLASS_TONE.dark.cover,
    borderColor: GLASS_TONE.dark.lineColor,
    borderAlpha: GLASS_TONE.dark.lineAlpha,
    outlineColor: "#000000",
    outlineAlpha: 0.12,
  },
};

/**
 * The glass of a school card. Goes as the first child of an element marked `data-glass-host`;
 * the host keeps its own CSS surface until the first glass frame lands, then the engine's
 * `[data-glass-ready]` rules drop the host's fill, edge and shadow.
 *
 * `live`: the particle field behind the page moves on its own, and still glass only takes a new
 * picture when the glass itself moves (a scroll, a resize, the pointer). Left still, the frost
 * would hold the first frame forever, so cards read the page again while the field runs.
 */
export function SchoolGlass({
  keepLiquid = false,
  live = true,
  tint = GLASS_TONE.light.cover,
  blur = 3,
  optics,
}: {
  keepLiquid?: boolean;
  live?: boolean;
  tint?: number;
  blur?: number;
  /** Yours over the card's own: a field adds a hairline so it reads on a card of the same glass. */
  optics?: GlassOptics;
}) {
  const lightweight = useStaticGlass();
  const [reduced, setReduced] = useState(() => window.matchMedia("(prefers-reduced-motion: reduce)").matches);

  useEffect(() => {
    const motion = window.matchMedia("(prefers-reduced-motion: reduce)");
    const update = () => setReduced(motion.matches);
    motion.addEventListener("change", update);
    return () => motion.removeEventListener("change", update);
  }, []);

  if (lightweight && !keepLiquid) return null;

  // A still field makes a still picture right: no reason to repaint then.
  const glass: GlassOptics = optics ? { ...CARD_OPTICS, ...optics, dark: { ...CARD_OPTICS.dark, ...optics.dark } } : CARD_OPTICS;
  return <GlassLayer material="clear" tint={tint} blur={blur} live={live && !reduced} swell={false} optics={glass} />;
}
