import { act, fireEvent, render, screen } from "@testing-library/react";
import copy from "copy-to-clipboard";
import { afterEach, describe, expect, it, vi } from "vitest";
import VolunteerCopyButton from "@/components/VolunteerCopyButton";

vi.mock("copy-to-clipboard", () => ({ default: vi.fn() }));

describe("VolunteerCopyButton", () => {
  afterEach(() => vi.useRealTimers());

  it("confirms the copied invitation for 1.6 seconds", async () => {
    vi.useFakeTimers();
    vi.mocked(copy).mockResolvedValueOnce(true);
    const link = "https://example.org/join/abc";
    render(<VolunteerCopyButton text={link} label="复制链接" />);
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "复制链接" }));
    });
    expect(copy).toHaveBeenCalledWith(link);
    expect(screen.getByRole("status")).toHaveTextContent("已复制");
    expect(screen.queryByText("已复制到剪贴板")).toBeNull();
    expect(document.querySelector(".school-copy-tip")).toBeNull();
    act(() => vi.advanceTimersByTime(1600));
    expect(screen.getByRole("status")).toBeEmptyDOMElement();
  });

  it("shows a failure inside the button when copying the list fails", async () => {
    vi.mocked(copy).mockResolvedValueOnce(false);
    render(<VolunteerCopyButton text={"张三\n李四"} label="复制失败名单" />);
    fireEvent.click(screen.getByRole("button", { name: "复制失败名单" }));
    expect(await screen.findByText("复制失败")).toBeInTheDocument();
    expect(copy).toHaveBeenCalledWith("张三\n李四");
    expect(screen.queryByText("已复制到剪贴板")).toBeNull();
  });
});
