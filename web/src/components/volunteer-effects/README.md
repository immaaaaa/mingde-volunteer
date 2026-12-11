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

`SplitText.tsx` adapts React Bits' SplitText props to the Web Animations API:
https://github.com/DavidHDev/react-bits/tree/main/src/ts-default/TextAnimations/SplitText
The same `ReactBits-LICENSE.md` applies.

It supports the React Bits surface this app uses — `effect` (`rise`, `fade`, `blur`,
`scale`), `splitType` (`chars`, `words`, `lines`), `staggerFrom` (`start`, `center`,
`end`, `random`), `trigger` (`view`, `mount`), `hoverEffect` (`lift`, `none`),
`loop`/`loopDelay`, `mask`, `threshold`, `rootMargin`, `textAlign` and
`onLetterAnimationComplete` — without adding GSAP. `delay` is the stagger in
milliseconds and `duration` is seconds per unit, as in the upstream API.

Details that keep it safe inside school headings: `\n` stays a real line break, the
split copy is `aria-hidden` behind a `mu-visually-hidden` full-text label, the
`random` order is seeded so a re-render never reshuffles, animations are cancelled
on unmount and on every re-split, and reduced motion reveals the text immediately
without transitioning. The mask wrapper uses `vertical-align: bottom` so the clip
box is excluded from the line-box height; adding a mask never reflows the heading.

Mounted on the auth-page promotional heading (`VolunteerAuth`) and on the
dashboard page title (`VolunteerDashboard`), where a tab change re-splits and
replays the entrance.
