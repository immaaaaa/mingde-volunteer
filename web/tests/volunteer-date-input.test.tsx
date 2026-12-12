import { fireEvent, render, screen } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import VolunteerDateInput from "@/components/VolunteerDateInput";

it("clamps leap days and preserves a calculated minute outside the five-minute grid", async () => {
  const change = vi.fn();
  render(<VolunteerDateInput type="datetime-local" aria-label="开始" value="2028-02-29T23:17" step={60} onValueChange={change} />);
  fireEvent.click(screen.getByLabelText("开始"));
  fireEvent.keyDown(await screen.findByRole("spinbutton", { name: "年" }), { key: "ArrowDown" });
  expect(screen.getByRole("spinbutton", { name: "日" })).toHaveAttribute("aria-valuenow", "28");
  expect(change).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "确定" }));
  expect(change).toHaveBeenCalledWith("2029-02-28T23:17");
});
it("keeps blank fields blank on cancel and prevents dates outside the registration window", async () => {
  const change = vi.fn();
  render(<VolunteerDateInput type="date" aria-label="参与日期" min="2028-04-02" max="2028-04-02" value="" onValueChange={change} />);
  fireEvent.click(screen.getByLabelText("参与日期"));
  fireEvent.keyDown(await screen.findByRole("spinbutton", { name: "日" }), { key: "ArrowUp" });
  expect(screen.getByRole("button", { name: "确定" })).toBeDisabled();
  fireEvent.click(screen.getByRole("button", { name: "取消" }));
  expect(change).not.toHaveBeenCalled();
});
it("moves through the student's available years without adding missing years", async () => {
  const change = vi.fn();
  render(<VolunteerDateInput type="year" years={[2022, 2026]} value="2026" onValueChange={change} />);
  fireEvent.click(screen.getByRole("button", { name: "2026年" }));
  fireEvent.keyDown(await screen.findByRole("spinbutton", { name: "年" }), { key: "ArrowUp" });
  fireEvent.click(screen.getByRole("button", { name: "确定" }));
  expect(change).toHaveBeenCalledWith("2022");
});
it("rolls minutes on a five-minute grid without changing the hour", async () => {
  const change = vi.fn();
  render(<VolunteerDateInput type="time" aria-label="备份" value="23:55" step={300} onValueChange={change} />);
  fireEvent.click(screen.getByLabelText("备份"));
  const minutes = await screen.findByRole("spinbutton", { name: "分" });
  fireEvent.wheel(minutes, { deltaY: 120 });
  expect(minutes).toHaveAttribute("aria-valuenow", "0");
  fireEvent.wheel(minutes, { deltaY: -100 });
  expect(minutes).toHaveAttribute("aria-valuenow", "55");
  fireEvent.wheel(minutes, { deltaY: 30 });
  fireEvent.click(screen.getByRole("button", { name: "确定" }));
  expect(change).toHaveBeenCalledWith("23:00");
});
