import { render, screen } from "@testing-library/react";
import { expect, it } from "vitest";
import { renderSlots } from "@/pages/VolunteerSlots";

it("groups timed shifts only while repeat participation is enabled", () => {
  const slots = ["25", "26"].map((day) => ({
    name: `摄影（11-${day} 09:00–10:00）`,
    claimed: 1,
    minutes: 60,
  }));
  const view = (repeat: boolean) => (
    <div>
      {renderSlots(slots, repeat, (item) => (
        <span key={item.name}>{item.name}</span>
      ))}
    </div>
  );
  const { rerender } = render(view(true));
  expect(screen.getByText("摄影").closest("details")).not.toBeNull();
  rerender(view(false));
  expect(screen.queryByText("摄影")).toBeNull();
  expect(screen.getByText(slots[0].name)).toBeTruthy();
  expect(screen.getByText(slots[1].name)).toBeTruthy();
});
