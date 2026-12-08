import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { schoolFetch } from "@/lib/volunteer-http";
import VolunteerUpdate from "@/pages/VolunteerUpdate";

vi.mock("@/lib/volunteer-http", () => ({ schoolFetch: vi.fn() }));

function mount() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <VolunteerUpdate />
    </QueryClientProvider>,
  );
}

describe("school update environment", () => {
  it("blocks uploads on an unsupported server before sending the update package", async () => {
    vi.mocked(schoolFetch).mockResolvedValue({
      json: async () => ({
        supported: false,
        reason: "当前服务运行于 windows，不支持网页自动更新。",
        platform: "windows",
        architecture: "amd64",
      }),
    } as Response);
    const { container } = mount();
    expect(await screen.findByText("当前服务运行于 windows，不支持网页自动更新。")).toBeInTheDocument();
    expect(screen.getByLabelText("更新包")).toBeDisabled();
    expect(screen.getByRole("button", { name: "导入并自动更新" })).toBeDisabled();
    fireEvent.submit(container.querySelector("form")!);
    expect(vi.mocked(schoolFetch).mock.calls.every(([, init]) => init?.method !== "POST")).toBe(true);
  });

  it("does not claim success or failure when the upload connection is lost", async () => {
    vi.mocked(schoolFetch).mockImplementation(async (_path, init) => {
      if (init?.method === "POST") throw new TypeError("Failed to fetch");
      return {
        json: async () => ({ supported: true, reason: "", platform: "linux", architecture: "amd64" }),
      } as Response;
    });
    const { container } = mount();
    await screen.findByText(/当前服务器：linux/);
    fireEvent.change(screen.getByLabelText("更新包"), { target: { files: [new File(["test"], "update.tar.gz")] } });
    fireEvent.submit(container.querySelector("form")!);
    expect(await screen.findByRole("alert")).toHaveTextContent("当前更新结果未确认");
  });
});
