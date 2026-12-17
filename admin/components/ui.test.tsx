import { describe, expect, it } from "vitest";
import { useState } from "react";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { PageHeader, PasswordInput } from "./ui";

describe("PageHeader", () => {
  it("lets a long unbroken title wrap instead of widening the page", () => {
    render(<PageHeader title={"a".repeat(120) + "@example.com"} />);
    const h1 = screen.getByRole("heading", { level: 1 });
    expect(h1.className).toMatch(/overflow-wrap|break-words|break-all/);
    expect(h1.className).toContain("min-w-0");
  });
});

describe("PasswordInput", () => {
  function Harness() {
    const [v, setV] = useState("");
    return (
      <form onSubmit={(e) => { e.preventDefault(); throw new Error("submitted"); }}>
        <label>Password<PasswordInput className="input" value={v} onChange={(e) => setV(e.target.value)} /></label>
      </form>
    );
  }

  it("shows and hides what was typed with an eye button that doesn't submit the form", async () => {
    render(<Harness />);
    const input = screen.getByLabelText("Password");
    await userEvent.type(input, "hunter22");
    expect(input).toHaveAttribute("type", "password");
    await userEvent.click(screen.getByRole("button", { name: "Show password" }));
    expect(input).toHaveAttribute("type", "text");
    expect(input).toHaveValue("hunter22");
    await userEvent.click(screen.getByRole("button", { name: "Hide password" }));
    expect(input).toHaveAttribute("type", "password");
  });
});
