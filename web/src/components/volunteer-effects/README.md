# School visual effects

`Particles.tsx` and `Particles.css` come from React Bits (David Haz):
https://github.com/DavidHDev/react-bits/tree/main/src/ts-default/Backgrounds/Particles
See `ReactBits-LICENSE.md` for MIT + Commons Clause terms. They are used as part of this school application.

The school wrapper limits particle counts and pixel ratio, follows theme and reduced motion,
and leaves the background outside the pointer hit area. The renderer pauses when hidden and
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
