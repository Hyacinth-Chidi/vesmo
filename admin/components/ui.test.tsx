import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import { PageHeader } from "./ui";

describe("PageHeader", () => {
  it("lets a long unbroken title wrap instead of widening the page", () => {
    render(<PageHeader title={"a".repeat(120) + "@example.com"} />);
    const h1 = screen.getByRole("heading", { level: 1 });
    expect(h1.className).toMatch(/overflow-wrap|break-words|break-all/);
    expect(h1.className).toContain("min-w-0");
  });
});
