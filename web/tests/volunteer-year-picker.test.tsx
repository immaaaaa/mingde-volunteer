import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import VolunteerYearPicker from "@/components/VolunteerYearPicker";

afterEach(() => vi.useRealTimers());

it("selects a year by typing and keeps the trigger label accessible", async () => {
  const changed = vi.fn();
  render(
    <>
      <label htmlFor="year">年份</label>
      <VolunteerYearPicker id="year" value="2026" onValueChange={changed} />
    </>,
  );
  fireEvent.click(screen.getByRole("button", { name: "年份" }));
  const year = await screen.findByRole("spinbutton", { name: "年" });
  expect(year).toHaveAttribute("aria-valuenow", "2026");
  for (const key of "2031") fireEvent.keyDown(year, { key });
  fireEvent.click(screen.getByRole("button", { name: "确定" }));
  expect(changed).toHaveBeenCalledWith("2031");
});

it("respects the upper year boundary and supports keyboard navigation", async () => {
  render(<VolunteerYearPicker id="year" value="9999" onValueChange={vi.fn()} />);
  fireEvent.click(screen.getByRole("button", { name: "9999年" }));
  const year = await screen.findByRole("spinbutton", { name: "年" });
  fireEvent.keyDown(year, { key: "ArrowDown" });
  expect(year).toHaveAttribute("aria-valuenow", "9999");
  fireEvent.keyDown(year, { key: "Home" });
  expect(year).toHaveAttribute("aria-valuenow", "1");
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
