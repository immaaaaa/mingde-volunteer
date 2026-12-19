# Liquid glass (vendored)

`engine.ts`, `dom-snapshot.ts`, `glass-layer.tsx` and `glass-card.tsx` come from
Bilal Abdullah Gürşen's Liquid Glass kit, MIT:
https://github.com/bilalgursen/liquid-glass
Only the files a card needs are copied; the kit's buttons, popups, tabs, toasts and the
`@ui-sdk/*` packages they build on are not, because nothing here uses them. The sources are
kept as they are published (hence the biome exclusion in `web/biome.json`): the engine's
shader and its numbers are the look.

`GlassCard` is used for the school login card (`web/src/pages/VolunteerAuth.tsx`): one WebGL2
engine draws every glass surface on the page, the card frosts and bends the page behind it, and
its rim pulls that picture towards its centre. Without WebGL2 the card keeps the CSS look
`GlassCard` ships with, and the panel's own surface until the first frame lands
(`[data-glass-ready]` drops the panel's fill, edge and shadow).

`controls/` is the kit's second renderer, for the switch on the school shell: `Switch`'s drawing
(`glass/{draw,physics,runtime,tokens}.ts`, `useGlassCanvas.ts`) is kept as published, and
`components/SchoolGlassSwitch.tsx` holds the switch itself, whose behaviour is a plain
`role="switch"` button instead of UI SDK's (this app does not carry `@ui-sdk/*`, so the kit's own
`controls/Switch.tsx` is not vendored).

`glass-popup.tsx` retains the vendored popup behaviour. Unlike the kit's Select (which needs `@ui-sdk/react`
for behaviour), it only needs `data-*` attributes on the popup element — `data-glass-popup`,
`data-open`, `data-starting-style`, `data-ending-style` — which Base UI already writes. So
`components/VolunteerSelect.tsx` composes Base UI's own Select primitives and hands the popup to
`GlassPopupSurface`, and the school's dropdowns get the kit's gooey opening without UI SDK.

`glass-popup.tsx` reads field and popup tint colours, coverage and surface borders from
`../school-glass-palette.ts`, shared with school cards, buttons and fields. CSS fallbacks in
`../../pages/volunteer.css` mirror that palette; keep both in step when tuning the material.

`glass-popup.tsx` also carries a motion adaptation: `const PACE = 1.5` at the top of the file, and
the view's `step` multiplies the frame time by it. Set it to `1` to restore the kit's own pace; the
whole motion (swell, neck, snap, item cascade, closing rewind) plays `PACE` times faster.
