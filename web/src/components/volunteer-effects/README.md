# School visual effects

`Antigravity.tsx` and `Antigravity.css` come from React Bits (David Haz), using the
TypeScript variant of the component and the preset supplied for the school pages:
https://github.com/DavidHDev/react-bits/tree/main/src/ts-default/Backgrounds/Antigravity
See `ReactBits-LICENSE.md` for MIT + Commons Clause terms. They are used as part of this school application.

`../VolunteerBackground.tsx` is the single page backdrop: every school page (login,
task square, activity detail, invitation) mounts it once behind the content. It keeps
the supplied preset (`colors`, `count`, `ringRadius`, `ambient`, `lerpSpeed`, …), caps
the pixel ratio, follows the live theme and reduced-motion setting (motion, rotation,
pointer interaction and the click burst switch off, the field stays static), and leaves
the field outside the pointer hit area through `.school-particle-field`. The renderer
preserves its WebGL drawing buffer so liquid-glass snapshots can read the particles
between frames and when reduced motion leaves the field still. It pauses when hidden
and releases its observers, listeners and GPU resources on unmount.

`GlideSelect.css` and `../VolunteerSelect.tsx` adapt React Bits' Glide Select corner
popup and translated highlight pill to the existing `@usememos/ui` Select:
https://github.com/DavidHDev/react-bits/tree/main/src/ts-default/Micro/GlideSelect
The same `ReactBits-LICENSE.md` applies. Base UI supplies keyboard navigation,
disabled items, required fields, form values, collision handling and portal placement.
Existing school option labels and selection handlers are retained.

`GooeyNav.tsx` and `GooeyNav.css` come from React Bits:
https://github.com/DavidHDev/react-bits/tree/main/src/ts-default/Components/GooeyNav
The same `ReactBits-LICENSE.md` applies. The school adapter retains the existing
choice labels, counts and click callbacks, uses package Buttons, supports controlled
selection and toggle groups, and follows live theme/reduced-motion changes. The
selection animation settles within 400 ms; large backdrop blurs are removed. The
primary-menu variant puts the same moving pill inside one SchoolGlass host, with
borderless choices in a vertical desktop list and the existing mobile row. Icons,
counts, page selection and keyboard focus remain on the original package buttons.

`../../pages/volunteer-buttons.css` applies the same flat pill, elastic hover and
eight-droplet press vocabulary to standalone controls using pseudo-elements. It
does not wrap or resize the controls, change their handlers, or allocate additional
WebGL contexts. Existing navigation groups retain the full GooeyNav renderer.

`SplitText.tsx` is React Bits' SplitText verbatim, on GSAP with ScrollTrigger,
the SplitText plugin and `@gsap/react` (`gsap.registerPlugin(ScrollTrigger,
GSAPSplitText, useGSAP)`), reached through the local module so no Club build is
needed:
https://github.com/DavidHDev/react-bits/tree/main/src/ts-default/TextAnimations/SplitText
The same `ReactBits-LICENSE.md` applies. The prop object has a TypeScript interface,
and the entrance reports progress so the school headline can overlap its two lines.
The spring and split logic are unchanged.

It keeps the full upstream surface: `effect` (`rise`, `fade`, `blur`, `flip`,
`pop`, `skew`, `wave`), `splitType` (`chars`, `words`, `lines`), `staggerFrom`
(`start`, `center`, `end`, `edges`, `random`), `trigger` (`view`, `load`, `hover`,
`click`), `hoverEffect` (`none`, `lift`, `wave`), `loop`/`loopDelay`, `mask`,
`from`/`to`, `ease`, `threshold`, `rootMargin`, `textAlign`, `tag`, `color`,
`accentColor`, `onLetterAnimationComplete` and the school
`onAnimationProgress` callback. `delay` is the stagger in
milliseconds and `duration` is seconds per unit.

Mounted on the auth-page promotional heading (`VolunteerAuth`, one instance per
line so the two-line lockup survives whitespace collapsing) and on the dashboard
page title (`VolunteerDashboard`), with `effect="rise"`, `splitType="chars"`,
`hoverEffect="lift"`, `staggerFrom="start"`, no loop and no mask. The dashboard
uses a 180 ms stagger and 1.25 s duration, playing once each time its page title
is mounted. The auth heading runs 60% faster (112.5 ms stagger, 0.78125 s duration).
The auth headline mounts its second line at 88% of the first line's entrance,
so its first letters arrive while the previous line settles. It reserves the second
line's space while it waits; reduced motion shows both
without waiting for an animation. A tab change re-splits and replays the entrance. Pass
`tag="span"` when the component sits inside a heading element.
