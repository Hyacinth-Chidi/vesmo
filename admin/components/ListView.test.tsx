import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import ListView from "./ListView";

type Row = { id: number; email: string };

describe("ListView", () => {
  it("listViewRendersCardsWithBreakableText", () => {
    const email = "a".repeat(110) + "@example.com";
    const { container } = render(
      <ListView<Row> rows={[{ id: 1, email }]} empty="Nothing here"
        columns={[{ header: "Email", cell: (r) => r.email, primary: true }]} href={(r) => `/customers/view?id=${r.id}`} />,
    );
    const table = container.querySelector("table")!;
    expect(table.className).toContain("hidden");
    expect(table.className).toContain("md:table");
    const card = container.querySelector("ul li")!;
    expect(card.className).toMatch(/break-words|overflow-wrap/);
    expect(screen.getAllByRole("link")[0]).toHaveAttribute("href", "/customers/view?id=1");
  });

  it("shows the empty text", () => {
    render(<ListView<Row> rows={[]} empty="No orders yet" columns={[{ header: "Email", cell: (r) => r.email }]} />);
    expect(screen.getAllByText("No orders yet").length).toBeGreaterThan(0);
  });
});
