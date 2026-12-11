import { act, fireEvent, render, screen } from "@testing-library/react";
import { Button } from "@usememos/ui";
import { useState } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import VolunteerGooeyNav from "@/components/VolunteerGooeyNav";

beforeEach(() => {
  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(null);
  vi.stubGlobal("matchMedia", () => Object.assign(new EventTarget(), { matches: false }));
});
afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

it("retains controlled selection, conditional choices, counts and original click events", () => {
  const clicked = vi.fn();
  function Choices({ canReview = false }: { canReview?: boolean }) {
    const [view, setView] = useState("overview");
    return (
      <VolunteerGooeyNav aria-label="义工时子栏">
        <button aria-current={view === "overview" ? "page" : undefined} onClick={() => setView("overview")}>
          活动总览
        </button>
        <>
          <button
            aria-current={view === "review" ? "page" : undefined}
            onClick={(event) => {
              clicked(event.type);
              setView("review");
            }}
          >
            待审批 <span>3</span>
          </button>
          {canReview && <button>隐藏选项</button>}
        </>
      </VolunteerGooeyNav>
    );
  }
  render(<Choices />);
  const review = screen.getByRole("button", { name: "待审批 3" });
  fireEvent.click(review);
  expect(review).toHaveAttribute("aria-current", "page");
  expect(screen.getByRole("button", { name: "活动总览" })).not.toHaveAttribute("aria-current");
  expect(screen.queryByRole("button", { name: "隐藏选项" })).not.toBeInTheDocument();
  fireEvent.click(review);
  expect(clicked).toHaveBeenCalledTimes(2);
  expect(clicked).toHaveBeenLastCalledWith("click");
});

it("retains toggle semantics and disabled choices", () => {
  const clicked = vi.fn();
  render(
    <VolunteerGooeyNav aria-label="归档视图" selectionMode="toggle">
      <button aria-pressed={true}>导出批次</button>
      <button aria-pressed={false} disabled onClick={clicked}>
        回收站
      </button>
    </VolunteerGooeyNav>,
  );
  expect(screen.getByRole("group", { name: "归档视图" })).toBeInTheDocument();
  expect(screen.getByRole("button", { name: "导出批次" })).toHaveAttribute("aria-pressed", "true");
  const disabled = screen.getByRole("button", { name: "回收站" });
  expect(disabled).toBeDisabled();
  fireEvent.click(disabled);
  expect(clicked).not.toHaveBeenCalled();
});

it("keeps the selection through live theme and reduced-motion changes and unsubscribes", async () => {
  const originalTheme = document.documentElement.dataset.theme;
  const motion = Object.assign(new EventTarget(), { matches: false });
  const remove = vi.spyOn(motion, "removeEventListener");
  vi.stubGlobal("matchMedia", () => motion);
  document.documentElement.dataset.theme = "light";
  const { unmount } = render(
    <VolunteerGooeyNav aria-label="义工时子栏">
      <button>活动总览</button>
      <button aria-current="page">待审批</button>
    </VolunteerGooeyNav>,
  );
  const nav = screen.getByRole("navigation", { name: "义工时子栏" });
  expect(nav.style.getPropertyValue("--gn-pill")).toBe("#526b91");
  await act(async () => {
    motion.matches = true;
    motion.dispatchEvent(new Event("change"));
    document.documentElement.dataset.theme = "dark";
  });
  expect(screen.getByRole("navigation", { name: "义工时子栏" }).style.getPropertyValue("--gn-pill")).toBe("#e5e5e5");
  expect(screen.getByRole("button", { name: "待审批" })).toHaveAttribute("aria-current", "page");
  unmount();
  expect(remove).toHaveBeenCalledWith("change", expect.any(Function));
  if (originalTheme === undefined) delete document.documentElement.dataset.theme;
  else document.documentElement.dataset.theme = originalTheme;
});

it("keeps sidebar icons and moves the current page within one glass host", () => {
  function Sidebar() {
    const [page, setPage] = useState("tasks");
    return (
      <VolunteerGooeyNav variant="sidebar" aria-label="校务功能">
        <Button
          icon={<span data-testid="tasks-icon" />}
          aria-current={page === "tasks" ? "page" : undefined}
          onClick={() => setPage("tasks")}
        >
          任务广场
        </Button>
        <button aria-current={page === "hours" ? "page" : undefined} onClick={() => setPage("hours")}>
          义工时
        </button>
      </VolunteerGooeyNav>
    );
  }
  const { container } = render(<Sidebar />);
  const nav = screen.getByRole("navigation", { name: "校务功能" });
  expect(nav.closest("[data-glass-host]")).toHaveClass("school-primary-nav-glass");
  expect(container.querySelectorAll(".school-primary-nav-glass")).toHaveLength(1);
  expect(screen.getByTestId("tasks-icon")).toBeInTheDocument();
  const indicator = nav.querySelector(".school-glass-menu-indicator");
  expect(indicator).toBeInTheDocument();
  fireEvent.click(screen.getByRole("button", { name: "义工时" }));
  expect(screen.getByRole("button", { name: "义工时" })).toHaveAttribute("aria-current", "page");
  expect(screen.getByRole("button", { name: "任务广场" })).not.toHaveAttribute("aria-current");
  expect(nav.querySelector(".school-glass-menu-indicator")).toBe(indicator);
});
