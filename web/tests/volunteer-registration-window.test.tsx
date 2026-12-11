import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { schoolFetch } from "@/lib/volunteer-http";
import VolunteerRegistrationWindow from "@/pages/VolunteerRegistrationWindow";

vi.mock("@/lib/volunteer-http", () => ({ schoolFetch: vi.fn() }));

function mount() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <VolunteerRegistrationWindow />
    </QueryClientProvider>,
  );
  return client;
}

describe("limited student registration approval", () => {
  it("opens a numeric duration and switches to cancellation", async () => {
    vi.mocked(schoolFetch).mockImplementation(async (_path, init) => {
      const active = init?.method === "PUT";
      return {
        json: async () => ({ remainingSeconds: active ? 3600 : 0, expiresAt: active ? "2099-12-07T04:00:00Z" : "" }),
      } as Response;
    });
    const client = mount();
    await waitFor(() => expect(screen.getByRole("button", { name: "开启免审核" })).toBeEnabled());
    fireEvent.change(screen.getByLabelText("免审核时长"), { target: { value: "2" } });
    fireEvent.click(screen.getByLabelText("免审核时间单位"));
    fireEvent.keyDown(await screen.findByRole("option", { name: "小时" }), { key: "Enter" });
    fireEvent.click(screen.getByRole("button", { name: "开启免审核" }));
    expect(await screen.findByRole("button", { name: "取消" })).toBeInTheDocument();
    expect(schoolFetch).toHaveBeenCalledWith("registration-window", { method: "PUT", body: JSON.stringify({ amount: 2, unit: "hour" }) });
    fireEvent.click(screen.getByRole("button", { name: "取消" }));
    expect(await screen.findByRole("button", { name: "开启免审核" })).toBeInTheDocument();
    expect(schoolFetch).toHaveBeenCalledWith("registration-window", { method: "DELETE" });
    client.clear();
  });

  it("returns to opening controls when the server-provided time expires", async () => {
    vi.mocked(schoolFetch).mockResolvedValue({
      json: async () => ({ remainingSeconds: 1, expiresAt: "2099-12-07T04:00:00Z" }),
    } as Response);
    const client = mount();
    await screen.findByRole("button", { name: "取消" });
    expect(await screen.findByRole("button", { name: "开启免审核" }, { timeout: 3000 })).toBeInTheDocument();
    client.clear();
  });
});
