import { Button } from "@usememos/ui";
import {
  Children,
  type ComponentProps,
  type CSSProperties,
  Fragment,
  isValidElement,
  type MouseEvent,
  type ReactNode,
  useEffect,
  useRef,
  useState,
} from "react";
import { SchoolGlass } from "@/components/SchoolGlass";
import GooeyNav from "@/components/volunteer-effects/GooeyNav";
import { useStaticGlass } from "@/contexts/StaticGlass";
import "./volunteer-effects/VolunteerGooeyNav.css";

interface Choice {
  children: ReactNode;
  icon?: ComponentProps<typeof Button>["icon"];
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

  const lightweight = useStaticGlass();
  const sidebar = variant === "sidebar";
  const indicator = useRef<HTMLSpanElement>(null);
  const previousActive = useRef(active);
  useEffect(() => {
    const changed = previousActive.current !== active;
    previousActive.current = active;
    if (!changed || reduced) return;
    const animation = indicator.current?.animate?.([{ opacity: lightweight ? 0.75 : 0.58 }, { opacity: 1 }], {
      duration: lightweight ? 260 : 310,
      easing: "ease-out",
    });
    return () => animation?.cancel();
  }, [active, reduced, lightweight]);

  if (sidebar) {
    return (
      <div className="school-primary-nav-glass" data-glass-host>
        <SchoolGlass />
        <nav
          className="school-glass-menu"
          aria-label={label}
          style={{ "--menu-index": active, "--menu-count": choices.length } as CSSProperties}
        >
          <span ref={indicator} className="school-glass-menu-indicator" aria-hidden="true" />
          {choices.map((choice, index) => (
            <Button
              key={index}
              type="button"
              variant="ghost"
              icon={choice.icon}
              aria-current={index === active ? "page" : undefined}
              disabled={choice.disabled}
              onClick={choice.onClick}
            >
              {choice.children}
            </Button>
          ))}
        </nav>
      </div>
    );
  }
  return (
    <GooeyNav
      key={reduced ? "still" : "motion"}
      className="school-gooey-nav"
      ariaLabel={label}
      selectionMode={selectionMode}
      items={choices.map((choice) => ({ label: choice.children, icon: choice.icon, disabled: choice.disabled }))}
      activeIndex={active}
      theme={dark ? "dark" : "light"}
      color={dark ? "#e5e5e5" : "#526b91"}
      activeTextColor={dark ? "#1c1c1c" : "#ffffff"}
      size="md"
      frame
      particleCount={reduced ? 0 : 8}
      spread={12}
      animationTime={280}
      timeVariance={40}
      gooeyness={0.65}
      wobble={0.45}
      hoverEffect={!reduced}
      onChange={(index, _item, event) => choices[index].onClick?.(event as MouseEvent<HTMLButtonElement>)}
    />
  );
}
