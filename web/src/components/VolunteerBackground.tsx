import { useEffect, useState } from "react";
import Particles from "@/components/volunteer-effects/Particles";

export default function VolunteerBackground() {
  const [dark, setDark] = useState(() => document.documentElement.dataset.theme === "dark");
  const [compact, setCompact] = useState(() => window.matchMedia("(max-width: 849px)").matches);
  const [reduced, setReduced] = useState(() => window.matchMedia("(prefers-reduced-motion: reduce)").matches);

  useEffect(() => {
    const mobile = window.matchMedia("(max-width: 849px)");
    const motion = window.matchMedia("(prefers-reduced-motion: reduce)");
    const updateTheme = () => setDark(document.documentElement.dataset.theme === "dark");
    const updateMobile = () => setCompact(mobile.matches);
    const updateMotion = () => setReduced(motion.matches);
    const observer = new MutationObserver(updateTheme);
    observer.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] });
    mobile.addEventListener("change", updateMobile);
    motion.addEventListener("change", updateMotion);
    return () => {
      observer.disconnect();
      mobile.removeEventListener("change", updateMobile);
      motion.removeEventListener("change", updateMotion);
    };
  }, []);

  return (
    <div className="school-particle-background" aria-hidden="true">
      <Particles
        key={reduced ? "still" : "motion"}
        particleCount={compact ? 45 : 100}
        particleColors={dark ? ["#b9c5d6", "#eeeeee"] : ["#526b91", "#8d9aad"]}
        particleBaseSize={85}
        speed={0.035}
        pixelRatio={1}
        opacity={dark ? 0.45 : 0.32}
        glow={0.12}
        moveParticlesOnHover={!compact && !reduced}
        particleHoverFactor={0.25}
        intro={false}
        clickBurst={false}
        paused={reduced}
        lightMode={!dark}
      />
    </div>
  );
}
