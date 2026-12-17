import { useState } from "react";
import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Field } from "./Sheet";

function Harness({ type }: { type?: string }) {
  const [v, setV] = useState("");
  return <Field label="Password" type={type} value={v} onChange={setV} />;
}

describe("Field", () => {
  it("a password field has an eye button that shows and hides what was typed", async () => {
    render(<Harness type="password" />);
    const input = screen.getByLabelText("Password");
    await userEvent.type(input, "secret-pass");
    expect(input).toHaveAttribute("type", "password");

    await userEvent.click(screen.getByRole("button", { name: "Show password" }));
    expect(input).toHaveAttribute("type", "text");
    expect(input).toHaveValue("secret-pass");

    await userEvent.click(screen.getByRole("button", { name: "Hide password" }));
    expect(input).toHaveAttribute("type", "password");
  });

  it("the eye button doesn't submit the form", async () => {
    let submitted = 0;
    render(
      <form onSubmit={(e) => { e.preventDefault(); submitted++; }}>
        <Harness type="password" />
      </form>,
    );
    await userEvent.click(screen.getByRole("button", { name: "Show password" }));
    expect(submitted).toBe(0);
  });

  it("other fields have no eye button", () => {
    render(<Harness type="email" />);
    expect(screen.queryByRole("button")).toBeNull();
  });
});
