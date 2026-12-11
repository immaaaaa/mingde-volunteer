import { act, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import VolunteerAuthBackground from "@/components/VolunteerAuthBackground";
import VolunteerAuth from "@/pages/VolunteerAuth";

const profile = vi.hoisted(() => ({ needsSetup: false }));
vi.mock("@/contexts/AuthContext", () => ({ useAuth: () => ({ currentUser: undefined }) }));
vi.mock("@/contexts/InstanceContext", () => ({ useInstance: () => ({ profile, initialize: vi.fn() }) }));
vi.mock("@/components/PasswordSignInForm", () => ({ default: () => <form aria-label="登录表单" /> }));
vi.mock("@/components/VolunteerThemeSwitch", () => ({ default: () => null }));
vi.mock("@/components/volunteer-effects/DotField", () => ({
  default: (props: { waveAmplitude: number; speed: number; interactive: boolean; lightMode: boolean }) => (
    <div
      data-testid="dotfield"
      data-wave={props.waveAmplitude}
      data-speed={props.speed}
      data-interactive={props.interactive}
      data-light={props.lightMode}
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

it("follows live theme and reduced motion, resumes animation, and removes its listener", async () => {
  const originalTheme = document.documentElement.dataset.theme;
  const motion = Object.assign(new EventTarget(), { matches: false });
  const remove = vi.spyOn(motion, "removeEventListener");
  vi.stubGlobal("matchMedia", () => motion);
  document.documentElement.dataset.theme = "light";
  const { unmount } = render(<VolunteerAuthBackground />);
  expect(screen.getByTestId("dotfield")).toHaveAttribute("data-wave", "7.5");
  expect(screen.getByTestId("dotfield")).toHaveAttribute("data-speed", "1.5");
  expect(screen.getByTestId("dotfield")).toHaveAttribute("data-light", "true");

  await act(async () => {
    motion.matches = true;
    motion.dispatchEvent(new Event("change"));
    document.documentElement.dataset.theme = "dark";
  });
  expect(screen.getByTestId("dotfield")).toHaveAttribute("data-speed", "0");
  expect(screen.getByTestId("dotfield")).toHaveAttribute("data-wave", "0");
  expect(screen.getByTestId("dotfield")).toHaveAttribute("data-interactive", "false");
  expect(screen.getByTestId("dotfield")).toHaveAttribute("data-light", "false");
  act(() => {
    motion.matches = false;
    motion.dispatchEvent(new Event("change"));
  });
  expect(screen.getByTestId("dotfield")).toHaveAttribute("data-speed", "1.5");
  unmount();
  expect(remove).toHaveBeenCalledWith("change", expect.any(Function));
  if (originalTheme === undefined) delete document.documentElement.dataset.theme;
  else document.documentElement.dataset.theme = originalTheme;
});

it("mounts DotField behind the login form", () => {
  const { container } = render(
    <MemoryRouter>
      <VolunteerAuth />
    </MemoryRouter>,
  );
  expect(screen.getByRole("form", { name: "登录表单" })).toBeInTheDocument();
  expect(screen.getByTestId("dotfield")).toBeInTheDocument();
  expect(container.querySelector(".school-auth-dotfield")).toHaveAttribute("aria-hidden", "true");
});

it.each(["signup", "setup"])("does not mount DotField on %s", (mode) => {
  profile.needsSetup = mode === "setup";
  render(
    <MemoryRouter>
      <VolunteerAuth signup={mode === "signup"} />
    </MemoryRouter>,
  );
  expect(screen.queryByTestId("dotfield")).not.toBeInTheDocument();
});
