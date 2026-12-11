# School visual effects

`DotField.tsx` and `DotField.css` come from React Bits (David Haz), using the
TypeScript variant of the component and preset supplied for the login page:
https://github.com/DavidHDev/react-bits/tree/main/src/ts-default/Backgrounds/DotField
See `ReactBits-LICENSE.md` for MIT + Commons Clause terms. They are used as part of this school application.

`../VolunteerAuthBackground.tsx` mounts only on login, caps pixel ratio, follows theme and
reduced motion, and leaves the background outside the pointer hit area. The renderer pauses when hidden and
releases its observers, listeners and GPU resources on unmount.

`../../pages/volunteer-glass.css` adapts the clear/tinted fallback surface from LeiBox's
`liquid-glass-button`, by Bilal Abdullah Gürşen:
https://leibox.pantoria.cn/docs/animations/liquid-glass-button
https://github.com/bilalgursen/liquid-glass
See `LeiBox-LICENSE`. It retains Base UI controls and uses small local backdrop filters,
without the upstream WebGL refraction renderer or UI SDK dependencies.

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
