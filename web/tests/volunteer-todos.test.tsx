import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { schoolFetch } from "@/lib/volunteer-http";
import VolunteerTodos from "@/pages/VolunteerTodos";

const { invalidateQueries, data } = vi.hoisted(() => ({
  invalidateQueries: vi.fn(async () => undefined),
  data: {
    pending: 1,
    unread: 1,
    items: [
      {
        key: "signature:12",
        version: "2",
        kind: "signature",
        title: "每周值班",
        detail: "请补签",
        count: 1,
        unread: true,
        entries: [{ enrollmentId: 12, registrationId: 0, label: "学生甲", checkIn: "2026-12-05T01:00:00Z" }],
      },
    ],
  },
}));
vi.mock("@tanstack/react-query", () => ({ useQueryClient: () => ({ invalidateQueries }) }));
vi.mock("@/hooks/useVolunteerTodos", () => ({
  useVolunteerTodos: () => ({ data, error: null, refetch: vi.fn() }),
  volunteerTodosKey: ["volunteer-todos"],
}));
vi.mock("@/lib/volunteer-http", () => ({ schoolFetch: vi.fn(async () => ({})) }));

describe("school todos", () => {
  it("only shows the red dot for unread messages", () => {
    const { rerender } = render(<VolunteerTodos onOpen={vi.fn()} />);
    const trigger = screen.getByRole("button", { name: "待办提醒，1 项未读" });
    expect(trigger.querySelector("circle")).toBeInTheDocument();
    fireEvent.mouseEnter(trigger);
    expect(schoolFetch).not.toHaveBeenCalled();
    data.unread = 0;
    rerender(<VolunteerTodos onOpen={vi.fn()} />);
    data.unread = 1;
    expect(trigger.querySelector("circle")).toBeNull();
    expect(trigger).toHaveAccessibleName("待办提醒");
  });

  it("marks only the displayed version as read and opens the exact record without resolving it", async () => {
    const open = vi.fn();
    render(<VolunteerTodos onOpen={open} />);
    fireEvent.click(screen.getByRole("button", { name: "待办提醒，1 项未读" }));
    await waitFor(() =>
      expect(schoolFetch).toHaveBeenCalledWith("todos/read", {
        method: "POST",
        body: JSON.stringify({ items: [{ key: "signature:12", version: "2" }] }),
      }),
    );
    expect(screen.getByText(/待处理 1 条/)).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "去处理" }));
    expect(open).toHaveBeenCalledWith(data.items[0], data.items[0].entries[0]);
    expect(vi.mocked(schoolFetch).mock.calls.every(([path]) => path === "todos/read")).toBe(true);
  });
});
