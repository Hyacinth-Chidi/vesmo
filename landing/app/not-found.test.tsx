import { expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import NotFound from "./not-found";

it("offers a way home from a missing page", () => {
  render(<NotFound />);
  expect(screen.getByRole("heading", { name: "This page doesn't exist" })).toBeInTheDocument();
  expect(screen.getByRole("link", { name: "Go to the home page" })).toHaveAttribute("href", "/");
});
