import { act, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import VolunteerBackground from "@/components/VolunteerBackground";
import VolunteerAuth from "@/pages/VolunteerAuth";

const profile = vi.hoisted(() => ({ needsSetup: false }));
vi.mock("@/contexts/AuthContext", () => ({ useAuth: () => ({ currentUser: undefined }) }));
vi.mock("@/contexts/InstanceContext", () => ({ useInstance: () => ({ profile, initialize: vi.fn() }) }));
vi.mock("@/components/PasswordSignInForm", () => ({ default: () => <form aria-label="登录表单" /> }));
vi.mock("@/components/VolunteerThemeSwitch", () => ({ default: () => null }));
vi.mock("@/components/volunteer-effects/Antigravity", () => ({
  default: (props: {
    autoAnimate: boolean;
    rotationSpeed: number;
    interactive: boolean;
    lightMode: boolean;
    count: number;
    colors: string[];
  }) => (
    <div
      data-testid="antigravity"
      data-auto={props.autoAnimate}
      data-rotation={props.rotationSpeed}
      data-interactive={props.interactive}
      data-light={props.lightMode}
      data-count={props.count}
      data-colors={props.colors.join(",")}
    />
  ),
}));

beforeEach(() => {
  profile.needsSetup = false;
  vi.stubGlobal("matchMedia", () => Object.assign(new EventTarget(), { matches: false }));
});

afterEach(() => {
  vi.unstubAllGlobals();
});

it("keeps particles moving across system motion changes and follows theme changes", async () => {
  const originalTheme = document.documentElement.dataset.theme;
  const motion = Object.assign(new EventTarget(), { matches: false });
  const remove = vi.spyOn(motion, "removeEventListener");
  vi.stubGlobal("matchMedia", (query: string) =>
    query.includes("reduced-motion") ? motion : Object.assign(new EventTarget(), { matches: false }),
  );
  document.documentElement.dataset.theme = "light";
  const { unmount } = render(<VolunteerBackground />);
  expect(screen.getByTestId("antigravity")).toHaveAttribute("data-count", "1080");
  expect(screen.getByTestId("antigravity")).toHaveAttribute("data-colors", "#1d50a2,#263243");
  expect(screen.getByTestId("antigravity")).toHaveAttribute("data-auto", "true");
  expect(screen.getByTestId("antigravity")).toHaveAttribute("data-rotation", "0.6");
  expect(screen.getByTestId("antigravity")).toHaveAttribute("data-light", "true");

  await act(async () => {
    motion.matches = true;
    motion.dispatchEvent(new Event("change"));
    document.documentElement.dataset.theme = "dark";
  });
  expect(screen.getByTestId("antigravity")).toHaveAttribute("data-auto", "true");
  expect(screen.getByTestId("antigravity")).toHaveAttribute("data-rotation", "0.6");
  expect(screen.getByTestId("antigravity")).toHaveAttribute("data-interactive", "true");
  expect(screen.getByTestId("antigravity")).toHaveAttribute("data-light", "false");
  act(() => {
    motion.matches = false;
    motion.dispatchEvent(new Event("change"));
  });
  expect(screen.getByTestId("antigravity")).toHaveAttribute("data-auto", "true");
  unmount();
  expect(remove).not.toHaveBeenCalled();
  if (originalTheme === undefined) delete document.documentElement.dataset.theme;
  else document.documentElement.dataset.theme = originalTheme;
});

it("mounts the particle field behind the login form", () => {
  const { container } = render(
    <MemoryRouter>
      <VolunteerAuth />
    </MemoryRouter>,
  );
  expect(screen.getByRole("form", { name: "登录表单" })).toBeInTheDocument();
  expect(screen.getByTestId("antigravity")).toBeInTheDocument();
  expect(container.querySelector(".school-particle-field")).toHaveAttribute("aria-hidden", "true");
});

it.each(["signup", "setup"])("keeps the particle field on %s", (mode) => {
  profile.needsSetup = mode === "setup";
  render(
    <MemoryRouter>
      <VolunteerAuth signup={mode === "signup"} />
    </MemoryRouter>,
  );
  expect(screen.getByTestId("antigravity")).toBeInTheDocument();
});

it("updates particle count when the viewport crosses the mobile breakpoint", () => {
  const viewport = Object.assign(new EventTarget(), { matches: true });
  const motion = Object.assign(new EventTarget(), { matches: false });
  vi.stubGlobal("matchMedia", (query: string) => (query.includes("max-width") ? viewport : motion));
  const removeViewport = vi.spyOn(viewport, "removeEventListener");
  const { unmount } = render(<VolunteerBackground />);
  expect(screen.getByTestId("antigravity")).toHaveAttribute("data-count", "320");
  act(() => {
    viewport.matches = false;
    viewport.dispatchEvent(new Event("change"));
  });
  expect(screen.getByTestId("antigravity")).toHaveAttribute("data-count", "1080");
  unmount();
  expect(removeViewport).toHaveBeenCalledWith("change", expect.any(Function));
});
