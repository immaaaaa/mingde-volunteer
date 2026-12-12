import { useEffect, useState } from "react";
import { SchoolGlassButton } from "@/components/SchoolGlassButton";
import { getInitialTheme, getSystemTheme, isDarkTheme, loadTheme, setupSystemThemeListener } from "@/utils/theme";

import "./volunteer-theme.css";

export default function VolunteerThemeSwitch() {
  const [preference, setPreference] = useState(getInitialTheme);
  const [systemTheme, setSystemTheme] = useState(getSystemTheme);
  const [clicked, setClicked] = useState(false);
  const dark = isDarkTheme(preference === "system" ? systemTheme : preference);

  useEffect(() => {
    if (preference !== "system") return;
    return setupSystemThemeListener(() => {
      loadTheme("system");
      setSystemTheme(getSystemTheme());
    });
  }, [preference]);

  const label = dark ? "切换到浅色模式" : "切换到深色模式";
  return (
    <SchoolGlassButton
      className="school-theme-switch"
      type="button"
      variant="neutral"
      aria-label={label}
      title={label}
      onClick={(event) => {
        const page = event.currentTarget.closest<HTMLElement>(".school-shell, .school-auth");
        if (page && !window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
          page.querySelector(".school-theme-reveal")?.remove();
          const rect = event.currentTarget.getBoundingClientRect();
          const x = event.detail ? event.clientX : rect.left + rect.width / 2;
          const y = event.detail ? event.clientY : rect.top + rect.height / 2;
          const radius = Math.hypot(Math.max(x, innerWidth - x), Math.max(y, innerHeight - y));
          const layer = document.createElement("div");
          layer.className = "school-theme-reveal";
          layer.setAttribute("aria-hidden", "true");
          layer.style.backgroundColor = getComputedStyle(page).backgroundColor;
          layer.style.setProperty("--school-origin", x + "px " + y + "px");
          layer.style.setProperty("--school-reach", radius + "px");
          page.appendChild(layer);
          layer.addEventListener("animationend", () => layer.remove(), { once: true });
          layer.addEventListener("animationcancel", () => layer.remove(), { once: true });
        }
        const next = dark ? "default" : "default-dark";
        loadTheme(next);
        setPreference(next);
        setClicked(true);
      }}
    >
      <svg
        aria-hidden="true"
        viewBox="0 0 32 32"
        width="32"
        height="32"
        fill="none"
        stroke="currentColor"
        strokeLinecap="round"
        strokeLinejoin="round"
        data-animate={clicked}
      >
        {dark ? (
          <path
            className="school-moon"
            d="M25 16.79C24.562 21.526 20.516 25.104 15.762 24.958S7.188 20.992 7.042 16.238C6.896 11.484 10.474 7.438 15.21 7C13.15 9.786 13.439 13.661 15.889 16.111S22.214 18.85 25 16.79Z"
          />
        ) : (
          <>
            <path
              className="school-sun-rays"
              d="M16 5v2m0 18v2M8.22 8.22l1.42 1.42m12.72 12.72 1.42 1.42M5 16h2m18 0h2M8.22 23.78l1.42-1.42m12.72-12.72 1.42-1.42"
            />
            <circle cx="16" cy="16" r="5" />
          </>
        )}
      </svg>
    </SchoolGlassButton>
  );
}
