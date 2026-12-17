import { afterEach, describe, expect, it, vi } from "vitest";
import { act, render, screen } from "@testing-library/react";
import { ToastHost, toast } from "@/components/Toast";

afterEach(() => {
  vi.useRealTimers();
});

describe("toasts", () => {
  it("a toast doesn't outlive the page that showed it", () => {
    const first = render(<ToastHost />);
    act(() => toast("Code copied", "success"));
    first.unmount();
    render(<ToastHost />);
    expect(screen.getByRole("status")).toHaveTextContent(/^$/);
  });

  it("a new toast replaces the old one; success shows the black-and-white tick", () => {
    render(<ToastHost />);
    act(() => toast("Something went wrong.", "error"));
    act(() => toast("Code copied", "success"));
    expect(screen.queryByText("Something went wrong.")).toBeNull();
    const status = screen.getByRole("status");
    expect(status).toHaveTextContent("Code copied");
    const circle = status.querySelector("svg circle");
    const tick = status.querySelector("svg path");
    expect(circle?.getAttribute("fill")).toBe("#fff");
    expect(tick?.getAttribute("stroke")).toBe("#000");
  });

  it("errors show a red mark and leave after about three seconds", () => {
    vi.useFakeTimers();
    render(<ToastHost />);
    act(() => toast("Payment didn't go through.", "error"));
    expect(screen.getByRole("status").querySelector(".toast-icon-error")).not.toBeNull();
    act(() => vi.advanceTimersByTime(3500));
    expect(screen.queryByText("Payment didn't go through.")).toBeNull();
  });
});
