import { act, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import VolunteerBackground from "@/components/VolunteerBackground";

vi.mock("@/components/volunteer-effects/Particles", () => ({
  default: (props: { particleCount: number; paused: boolean; lightMode: boolean }) => (
    <div data-testid="particles" data-count={props.particleCount} data-paused={props.paused} data-light={props.lightMode} />
  ),
}));

afterEach(() => vi.unstubAllGlobals());

it("follows live theme, mobile and reduced-motion changes and removes subscriptions", async () => {
  const originalTheme = document.documentElement.dataset.theme;
  const mobile = Object.assign(new EventTarget(), { matches: false });
  const motion = Object.assign(new EventTarget(), { matches: false });
  const removeMobile = vi.spyOn(mobile, "removeEventListener");
  const removeMotion = vi.spyOn(motion, "removeEventListener");
  vi.stubGlobal("matchMedia", (query: string) => (query.includes("max-width") ? mobile : motion));
  document.documentElement.dataset.theme = "light";
  const { unmount } = render(<VolunteerBackground />);
  expect(screen.getByTestId("particles")).toHaveAttribute("data-count", "100");
  expect(screen.getByTestId("particles")).toHaveAttribute("data-paused", "false");
  expect(screen.getByTestId("particles")).toHaveAttribute("data-light", "true");

  await act(async () => {
    mobile.matches = true;
    mobile.dispatchEvent(new Event("change"));
    motion.matches = true;
    motion.dispatchEvent(new Event("change"));
    document.documentElement.dataset.theme = "dark";
  });
  expect(screen.getByTestId("particles")).toHaveAttribute("data-count", "45");
  expect(screen.getByTestId("particles")).toHaveAttribute("data-paused", "true");
  expect(screen.getByTestId("particles")).toHaveAttribute("data-light", "false");

  act(() => {
    motion.matches = false;
    motion.dispatchEvent(new Event("change"));
  });
  expect(screen.getByTestId("particles")).toHaveAttribute("data-paused", "false");
  unmount();
  expect(removeMobile).toHaveBeenCalledWith("change", expect.any(Function));
  expect(removeMotion).toHaveBeenCalledWith("change", expect.any(Function));
  if (originalTheme === undefined) delete document.documentElement.dataset.theme;
  else document.documentElement.dataset.theme = originalTheme;
});
