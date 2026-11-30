import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import VolunteerSignatureDialog from "@/pages/VolunteerSignatureDialog";

const pad = vi.hoisted(() => ({ isEmpty: vi.fn(() => false), clear: vi.fn(), off: vi.fn(), create: vi.fn() }));
vi.mock("signature_pad", () => ({
  default: class {
    constructor(canvas: HTMLCanvasElement) {
      pad.create(canvas);
    }
    isEmpty = pad.isEmpty;
    clear = pad.clear;
    off = pad.off;
  },
}));

describe("volunteer signature dialog", () => {
  it("initializes the mounted canvas and returns its signature", async () => {
    vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue({ scale: vi.fn() } as unknown as CanvasRenderingContext2D);
    vi.spyOn(HTMLCanvasElement.prototype, "toBlob").mockImplementation((callback) => callback(new Blob([new Uint8Array([1, 2, 3])])));
    const confirm = vi.fn();
    render(<VolunteerSignatureDialog onClose={vi.fn()} onConfirm={confirm} supplemental />);
    await waitFor(() => expect(pad.create).toHaveBeenCalled());
    fireEvent.click(screen.getByRole("button", { name: "确认签名" }));
    await waitFor(() => expect(confirm).toHaveBeenCalledWith(new Uint8Array([1, 2, 3])));
  });
});
