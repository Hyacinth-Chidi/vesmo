import { describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import ConfirmAction from "./ConfirmAction";
import { ApiError } from "@/lib/api";

describe("ConfirmAction", () => {
  it("confirmActionSubmitsOnce", async () => {
    let release!: () => void;
    const onConfirm = vi.fn(() => new Promise<void>((r) => (release = r)));
    render(<ConfirmAction label="Refund" title="Refund this order?" confirmLabel="Refund" onConfirm={onConfirm} />);
    const u = userEvent.setup();
    await u.click(screen.getByRole("button", { name: "Refund" }));
    const dialog = screen.getByRole("dialog");
    const confirm = screen.getAllByRole("button", { name: "Refund" }).find((b) => dialog.contains(b))!;
    await u.click(confirm);
    await u.click(confirm);
    expect(onConfirm).toHaveBeenCalledTimes(1);
    expect(confirm).toBeDisabled();
    release();
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
  });

  it("confirmActionRequiresReason", async () => {
    const onConfirm = vi.fn(async () => {});
    render(<ConfirmAction label="Reverse" title="Reverse payment?" confirmLabel="Reverse it" requireReason reasonLabel="Reason" onConfirm={onConfirm} />);
    const u = userEvent.setup();
    await u.click(screen.getByRole("button", { name: "Reverse" }));
    const confirm = screen.getByRole("button", { name: "Reverse it" });
    expect(confirm).toBeDisabled();
    await u.type(screen.getByLabelText("Reason"), "   ");
    expect(confirm).toBeDisabled();
    await u.type(screen.getByLabelText("Reason"), " chargeback ");
    expect(confirm).toBeEnabled();
    await u.click(confirm);
    expect(onConfirm).toHaveBeenCalledWith("chargeback");
  });

  it("confirmActionShowsError", async () => {
    const onConfirm = vi.fn(async () => { throw new ApiError("That isn't possible for this order now.", 409, "not_active"); });
    render(<ConfirmAction label="Refund" title="Refund?" confirmLabel="Yes, refund" onConfirm={onConfirm} />);
    const u = userEvent.setup();
    await u.click(screen.getByRole("button", { name: "Refund" }));
    await u.click(screen.getByRole("button", { name: "Yes, refund" }));
    expect(await screen.findByText("That isn't possible for this order now.")).toBeInTheDocument();
    expect(screen.getByRole("dialog")).toBeInTheDocument();
  });

  it("Escape closes the dialog", async () => {
    render(<ConfirmAction label="Block" title="Block?" confirmLabel="Block" onConfirm={async () => {}} />);
    const u = userEvent.setup();
    await u.click(screen.getByRole("button", { name: "Block" }));
    await u.keyboard("{Escape}");
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });
});
