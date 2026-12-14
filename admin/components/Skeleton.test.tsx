import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import { DetailSkeleton, FormSkeleton, ListSkeleton, Skeleton, SkeletonGroup } from "./Skeleton";

describe("skeletons", () => {
  it("a list skeleton is one loading status with rows of blocks", () => {
    const { container } = render(<ListSkeleton />);
    const status = screen.getByRole("status", { name: "Loading" });
    expect(status).toHaveAttribute("aria-busy", "true");
    expect(container.querySelectorAll("[data-skeleton-row]")).toHaveLength(8);
    expect(container.querySelectorAll("[data-skeleton-row]")[0].querySelectorAll(".skeleton")).toHaveLength(4);
  });

  it("sizes to rows and columns", () => {
    const { container } = render(<ListSkeleton rows={3} columns={2} />);
    expect(container.querySelectorAll("[data-skeleton-row]")).toHaveLength(3);
    expect(container.querySelectorAll(".skeleton")).toHaveLength(6);
  });

  it("blocks are hidden from screen readers; the group speaks once", () => {
    const { container } = render(<SkeletonGroup label="Loading orders"><Skeleton /><Skeleton /></SkeletonGroup>);
    expect(screen.getByRole("status", { name: "Loading orders" })).toBeInTheDocument();
    for (const b of container.querySelectorAll(".skeleton")) expect(b).toHaveAttribute("aria-hidden", "true");
  });

  it("detail and form skeletons are loading statuses", () => {
    render(<><DetailSkeleton /><FormSkeleton fields={2} /></>);
    expect(screen.getAllByRole("status", { name: "Loading" })).toHaveLength(2);
  });
});
