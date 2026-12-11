import { Children, Fragment, isValidElement, type MouseEvent, type ReactNode, useEffect, useState } from "react";
import { SchoolGlass } from "@/components/SchoolGlass";
import GooeyNav from "@/components/volunteer-effects/GooeyNav";
import "./volunteer-effects/VolunteerGooeyNav.css";

interface Choice {
  children: ReactNode;
  icon?: ReactNode;
  "aria-current"?: string;
  "aria-pressed"?: boolean;
  disabled?: boolean;
  onClick?: (event: MouseEvent<HTMLButtonElement>) => void;
}

/** Applies GooeyNav to existing adjacent choices without changing their selection handlers. */
export default function VolunteerGooeyNav({
  children,
  "aria-label": label,
  selectionMode = "navigation",
  variant = "inline",
}: {
  children: ReactNode;
  "aria-label": string;
  selectionMode?: "navigation" | "toggle";
  variant?: "inline" | "sidebar";
}) {
  const [dark, setDark] = useState(() => document.documentElement.dataset.theme === "dark");
  const [reduced, setReduced] = useState(() => window.matchMedia("(prefers-reduced-motion: reduce)").matches);
  const choices: Choice[] = [];
  const collect = (nodes: ReactNode) => {
    Children.forEach(nodes, (node) => {
      if (!isValidElement<Choice>(node)) return;
      if (node.type === Fragment) collect(node.props.children);
      else choices.push(node.props);
    });
  };
  collect(children);
  const active = choices.findIndex((choice) => choice["aria-current"] === "page" || choice["aria-pressed"] === true);
  if (active < 0) throw new Error("VolunteerGooeyNav requires an active choice.");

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

  const sidebar = variant === "sidebar";
  const navigation = (
    <GooeyNav
      key={reduced ? "still" : "motion"}
      className={`school-gooey-nav${sidebar ? " school-nav school-primary-nav" : ""}`}
      ariaLabel={label}
      selectionMode={selectionMode}
      items={choices.map((choice) => ({ label: choice.children, icon: choice.icon, disabled: choice.disabled }))}
      activeIndex={active}
      theme={dark ? "dark" : "light"}
      color={dark ? "#e5e5e5" : "#526b91"}
      activeTextColor={dark ? "#1c1c1c" : "#ffffff"}
      size="md"
      frame={!sidebar}
      particleCount={reduced ? 0 : sidebar ? 12 : 8}
      spread={sidebar ? 24 : 12}
      animationTime={280}
      timeVariance={40}
      gooeyness={sidebar ? 0.7 : 0.65}
      wobble={0.45}
      hoverEffect={!reduced && !sidebar}
      onChange={(index, _item, event) => choices[index].onClick?.(event as MouseEvent<HTMLButtonElement>)}
    />
  );

  return sidebar ? (
    <div className="school-primary-nav-glass" data-glass-host>
      <SchoolGlass />
      {navigation}
    </div>
  ) : (
    navigation
  );
}
