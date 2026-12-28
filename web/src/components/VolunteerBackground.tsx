import { useEffect, useState } from "react";
import Antigravity from "@/components/volunteer-effects/Antigravity";

export default function VolunteerBackground() {
  const [dark, setDark] = useState(() => document.documentElement.dataset.theme === "dark");
  const [mobile, setMobile] = useState(() => window.matchMedia("(max-width: 849px)").matches);

  useEffect(() => {
    const viewport = window.matchMedia("(max-width: 849px)");
    const updateViewport = () => setMobile(viewport.matches);
    const updateTheme = () => setDark(document.documentElement.dataset.theme === "dark");
    const observer = new MutationObserver(updateTheme);
    observer.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] });
    viewport.addEventListener("change", updateViewport);
    return () => {
      observer.disconnect();
      viewport.removeEventListener("change", updateViewport);
    };
  }, []);

  return (
    <div className="school-particle-field" aria-hidden="true">
      <Antigravity
        colors={["#1d50a2", "#263243"]}
        count={mobile ? 320 : 1080}
        magnetRadius={7.2}
        ringRadius={mobile ? 10.5 : 14.5}
        particleSize={mobile ? 0.37 : 0.42}
        autoAnimate
        colorMode="radial"
        colorSpeed={0.17}
        fieldStrength={4}
        waveAmplitude={2.4}
        waveSpeed={0.15}
        rotationSpeed={0.6}
        pulseSpeed={1.3}
        depthFactor={0.28}
        ambient={mobile ? 0.4 : 0.31}
        lerpSpeed={0.02}
        interactive
        clickBurst
        intro
        lightMode={!dark}
        maxDevicePixelRatio={1}
      />
    </div>
  );
}
