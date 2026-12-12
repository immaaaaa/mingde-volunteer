import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { useState } from "react";
import { afterEach, expect, it, vi } from "vitest";
import VolunteerMonthPicker from "@/components/VolunteerMonthPicker";

afterEach(() => vi.useRealTimers());

it("selects a month in another year and preserves accessible labels and form data", async () => {
  function Form() {
    const [value, setValue] = useState("2026-12");
    return (
      <form aria-label="导出月份">
        <label htmlFor="month">活动月份</label>
        <VolunteerMonthPicker id="month" name="month" value={value} onValueChange={setValue} />
      </form>
    );
  }
  render(<Form />);
  const trigger = screen.getByRole("button", { name: "活动月份" });
  expect(trigger).toHaveTextContent("2026年12月");
  fireEvent.click(trigger);
  const year = await screen.findByRole("spinbutton", { name: "年" });
  fireEvent.keyDown(year, { key: "ArrowDown" });
  fireEvent.keyDown(screen.getByRole("spinbutton", { name: "月" }), { key: "5" });
  expect(trigger).toHaveTextContent("2026年12月");
  fireEvent.click(screen.getByRole("button", { name: "确定" }));
  expect(trigger).toHaveTextContent("2027年5月");
  expect(new FormData(screen.getByRole("form") as HTMLFormElement).get("month")).toBe("2027-05");
  await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
});

it("supports arrow keys, year limits and Escape without changing the month", async () => {
  const changed = vi.fn();
  render(<VolunteerMonthPicker id="month" value="0001-01" onValueChange={changed} />);
  fireEvent.click(screen.getByRole("button", { name: "1年1月" }));
  const year = await screen.findByRole("spinbutton", { name: "年" });
  fireEvent.keyDown(year, { key: "ArrowUp" });
  expect(year).toHaveAttribute("aria-valuenow", "1");
  const month = screen.getByRole("spinbutton", { name: "月" });
  fireEvent.keyDown(month, { key: "End" });
  expect(month).toHaveAttribute("aria-valuenow", "12");
  fireEvent.keyDown(month, { key: "Escape" });
  await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
  expect(changed).not.toHaveBeenCalled();
});

it("uses Beijing time when selecting this month", async () => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-12-31T16:10:00Z"));
  const changed = vi.fn();
  render(<VolunteerMonthPicker id="month" value="2026-12" onValueChange={changed} />);
  fireEvent.click(screen.getByRole("button", { name: "2026年12月" }));
  fireEvent.click(await screen.findByRole("button", { name: "本月" }));
  expect(changed).toHaveBeenCalledWith("2027-01");
});
