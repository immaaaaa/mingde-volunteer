import { useEffect, useState } from "react";
import Antigravity from "@/components/volunteer-effects/Antigravity";

/**
 * The school-wide page background. React Bits' Antigravity preset supplied for the
 * login page, mounted once per page behind the content: it follows the live theme
 * and reduced-motion setting and never sits inside the pointer hit area.
 */
export default function VolunteerBackground() {
  const [dark, setDark] = useState(() => document.documentElement.dataset.theme === "dark");
  const [mobile, setMobile] = useState(() => window.matchMedia("(max-width: 849px)").matches);
  const [reduced, setReduced] = useState(() => window.matchMedia("(prefers-reduced-motion: reduce)").matches);

  useEffect(() => {
    const viewport = window.matchMedia("(max-width: 849px)");
    const updateViewport = () => setMobile(viewport.matches);
    const motion = window.matchMedia("(prefers-reduced-motion: reduce)");
    const updateTheme = () => setDark(document.documentElement.dataset.theme === "dark");
    const updateMotion = () => setReduced(motion.matches);
    const observer = new MutationObserver(updateTheme);
    observer.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] });
    motion.addEventListener("change", updateMotion);
    viewport.addEventListener("change", updateViewport);
    return () => {
      observer.disconnect();
      motion.removeEventListener("change", updateMotion);
      viewport.removeEventListener("change", updateViewport);
    };
  }, []);

  return (
    <div className="school-particle-field" aria-hidden="true">
      <Antigravity
        colors={["#1d50a2", "#263243"]}
        count={mobile ? 1000 : 3600}
        magnetRadius={6}
        ringRadius={14.5}
        particleSize={0.3}
        autoAnimate={!reduced}
        colorMode="radial"
        colorSpeed={0.17}
        fieldStrength={4}
        waveAmplitude={2.4}
        waveSpeed={0.15}
        rotationSpeed={reduced ? 0 : 0.6}
        pulseSpeed={1.3}
        depthFactor={0.15}
        ambient={0.31}
        lerpSpeed={0.02}
        interactive={!reduced}
        clickBurst={!reduced}
        intro={!reduced}
        lightMode={!dark}
        maxDevicePixelRatio={1}
      />
    </div>
  );
}
