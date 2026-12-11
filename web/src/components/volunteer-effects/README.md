# School visual effects

`DotField.tsx` and `DotField.css` come from React Bits (David Haz), using the
TypeScript variant of the component and preset supplied for the login page:
https://github.com/DavidHDev/react-bits/tree/main/src/ts-default/Backgrounds/DotField
See `ReactBits-LICENSE.md` for MIT + Commons Clause terms. They are used as part of this school application.

`../VolunteerAuthBackground.tsx` mounts only on login, caps pixel ratio, follows theme and
reduced motion, and leaves the background outside the pointer hit area. The renderer pauses when hidden and
releases its observers, listeners and GPU resources on unmount.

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
selection animation settles within 400 ms; large backdrop blurs are removed.

`../../pages/volunteer-buttons.css` applies the same flat pill, elastic hover and
eight-droplet press vocabulary to standalone controls using pseudo-elements. It
does not wrap or resize the controls, change their handlers, or allocate additional
WebGL contexts. Existing navigation groups retain the full GooeyNav renderer.

`SplitText.tsx` is React Bits' SplitText verbatim, on GSAP with ScrollTrigger,
the SplitText plugin and `@gsap/react` (`gsap.registerPlugin(ScrollTrigger,
GSAPSplitText, useGSAP)`), reached through the local module so no Club build is
needed:
https://github.com/DavidHDev/react-bits/tree/main/src/ts-default/TextAnimations/SplitText
The same `ReactBits-LICENSE.md` applies. Only the prop object gained a TypeScript
interface; the timeline, spring and split logic are unchanged.

It keeps the full upstream surface: `effect` (`rise`, `fade`, `blur`, `flip`,
`pop`, `skew`, `wave`), `splitType` (`chars`, `words`, `lines`), `staggerFrom`
(`start`, `center`, `end`, `edges`, `random`), `trigger` (`view`, `load`, `hover`,
`click`), `hoverEffect` (`none`, `lift`, `wave`), `loop`/`loopDelay`, `mask`,
`from`/`to`, `ease`, `threshold`, `rootMargin`, `textAlign`, `tag`, `color`,
`accentColor` and `onLetterAnimationComplete`. `delay` is the stagger in
milliseconds and `duration` is seconds per unit.

Mounted on the auth-page promotional heading (`VolunteerAuth`, one instance per
line so the two-line lockup survives whitespace collapsing) and on the dashboard
page title (`VolunteerDashboard`), both with the playground preset the school
copied (`effect="rise"`, `splitType="chars"`, `trigger="view"`,
`hoverEffect="lift"`, `staggerFrom="start"`, 180 ms stagger, 1.25 s duration,
no loop, no mask). A tab change re-splits and replays the entrance. Pass
`tag="span"` when the component sits inside a heading element.
