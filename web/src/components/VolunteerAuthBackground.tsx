import { useEffect, useState } from "react";
import DotField from "@/components/volunteer-effects/DotField";

export default function VolunteerAuthBackground() {
  const [dark, setDark] = useState(() => document.documentElement.dataset.theme === "dark");
  const [reduced, setReduced] = useState(() => window.matchMedia("(prefers-reduced-motion: reduce)").matches);

  useEffect(() => {
    const motion = window.matchMedia("(prefers-reduced-motion: reduce)");
    const updateTheme = () => setDark(document.documentElement.dataset.theme === "dark");
    const updateMotion = () => setReduced(motion.matches);
    const observer = new MutationObserver(updateTheme);
    observer.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] });
    motion.addEventListener("change", updateMotion);
    return () => {
      observer.disconnect();
      motion.removeEventListener("change", updateMotion);
    };
  }, []);

  return (
    <div className="school-auth-dotfield" aria-hidden="true">
      <DotField
        key={reduced ? "still" : "motion"}
        gradientFrom="#5227FF"
        gradientTo="#06b6d4"
        dotRadius={1.4}
        dotSpacing={23}
        cursorRadius={320}
        bulgeStrength={0.15}
        glowRadius={290}
        pattern="scatter"
        gradientAngle={198}
        glowIntensity={0.3}
        baseOpacity={0.3}
        waveAmplitude={reduced ? 0 : 7.5}
        speed={reduced ? 0 : 1.5}
        interactive={!reduced}
        holdToZoom={false}
        intro={false}
        lightMode={!dark}
        maxDevicePixelRatio={1}
      />
    </div>
  );
}
