import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import VolunteerYearPicker from "@/components/VolunteerYearPicker";

afterEach(() => vi.useRealTimers());

it("selects a year across pages and keeps the trigger label accessible", async () => {
  const changed = vi.fn();
  render(
    <>
      <label htmlFor="year">年份</label>
      <VolunteerYearPicker id="year" value="2026" onValueChange={changed} />
    </>,
  );
  fireEvent.click(screen.getByRole("button", { name: "年份" }));
  expect(await screen.findByRole("button", { name: "2026" })).toHaveAttribute("aria-pressed", "true");
  fireEvent.click(screen.getByRole("button", { name: "后十二年" }));
  fireEvent.click(screen.getByRole("button", { name: "2031" }));
  expect(changed).toHaveBeenCalledWith("2031");
});

it("respects the upper year boundary and supports grid navigation", async () => {
  render(<VolunteerYearPicker id="year" value="9999" onValueChange={vi.fn()} />);
  fireEvent.click(screen.getByRole("button", { name: "9999年" }));
  expect(await screen.findByRole("button", { name: "后十二年" })).toBeDisabled();
  fireEvent.keyDown(screen.getByRole("button", { name: "9997" }), { key: "End" });
  expect(screen.getByRole("button", { name: "9999" })).toHaveFocus();
});

it("uses the Beijing calendar year for the current year shortcut", async () => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-12-31T16:10:00Z"));
  const changed = vi.fn();
  render(<VolunteerYearPicker id="year" value="2026" onValueChange={changed} />);
  fireEvent.click(screen.getByRole("button", { name: "2026年" }));
  fireEvent.click(await screen.findByRole("button", { name: "今年" }));
  expect(changed).toHaveBeenCalledWith("2027");
});
