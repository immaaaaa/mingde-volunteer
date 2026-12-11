import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";
import VolunteerSelect from "@/components/VolunteerSelect";

describe("school Glide Select", () => {
  it("keeps labels, numeric values, disabled options and form data", async () => {
    const changed = vi.fn();
    function Form() {
      const [value, setValue] = useState("1");
      return (
        <form aria-label="活动表单">
          <label htmlFor="activity">选择活动</label>
          <VolunteerSelect
            id="activity"
            name="activity"
            value={value}
            onValueChange={(next) => {
              setValue(next);
              changed(next);
            }}
          >
            <option value={1}>整理图书</option>
            <option value={2} disabled>
              已有记录
            </option>
            <option value={3}>校园引导</option>
          </VolunteerSelect>
        </form>
      );
    }
    render(<Form />);
    const trigger = screen.getByRole("combobox", { name: "选择活动" });
    expect(trigger).toHaveTextContent("整理图书");
    fireEvent.click(trigger);
    const blocked = await screen.findByRole("option", { name: "已有记录" });
    expect(blocked).toHaveAttribute("aria-disabled", "true");
    fireEvent.click(blocked);
    expect(changed).not.toHaveBeenCalled();
    fireEvent.keyDown(screen.getByRole("option", { name: "校园引导" }), { key: "Enter" });
    await waitFor(() => expect(trigger).toHaveTextContent("校园引导"));
    expect(changed).toHaveBeenCalledWith("3");
    expect(new FormData(screen.getByRole("form") as HTMLFormElement).get("activity")).toBe("3");
  });

  it("preserves uncontrolled defaults, disabled controls and implicit option values", () => {
    render(
      <VolunteerSelect aria-label="年份" defaultValue="2026" disabled onValueChange={vi.fn()}>
        <option>2025</option>
        <option>2026</option>
      </VolunteerSelect>,
    );
    expect(screen.getByRole("combobox", { name: "年份" })).toBeDisabled();
    expect(screen.getByRole("combobox", { name: "年份" })).toHaveTextContent("2026");
  });

  it("requires a nonempty option before form submission", () => {
    render(
      <form aria-label="必填表单">
        <VolunteerSelect aria-label="活动" name="activity" value="" required onValueChange={vi.fn()}>
          <option value="">请选择活动</option>
          <option value="one">整理图书</option>
        </VolunteerSelect>
      </form>,
    );
    expect((screen.getByRole("form") as HTMLFormElement).checkValidity()).toBe(false);
  });
});
