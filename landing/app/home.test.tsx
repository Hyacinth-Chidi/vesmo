import { describe, expect, it } from "vitest";
import { render, screen, within } from "@testing-library/react";
import Home from "./page";
import PlayButton from "@/components/PlayButton";
import { mockFetch } from "@/test/mockFetch";

describe("home", () => {
  it("says what Vesmo does and how it works", () => {
    mockFetch({});
    render(<Home />);
    expect(screen.getByRole("heading", { level: 1, name: /^A number for every app that needs to text\s+you\.$/ })).toBeInTheDocument();
    for (const step of ["Pick the app", "Choose a country", "Copy the code"]) {
      expect(screen.getByRole("heading", { name: step })).toBeInTheDocument();
    }
    expect(screen.getByText("No code, no charge")).toBeInTheDocument();
  });

  it("links the legal pages and support in the footer", () => {
    mockFetch({});
    render(<Home />);
    const footer = screen.getByRole("contentinfo");
    expect(within(footer).getByRole("link", { name: "Terms" })).toHaveAttribute("href", "/terms/");
    expect(within(footer).getByRole("link", { name: "Privacy" })).toHaveAttribute("href", "/privacy/");
    expect(within(footer).getByRole("link", { name: "Delete account" })).toHaveAttribute("href", "/delete-account/");
    expect(within(footer).getByRole("link", { name: "support@techfamz.com" })).toHaveAttribute("href", "mailto:support@techfamz.com");
  });

  it("shows the Vesmo mark in the header", () => {
    mockFetch({});
    render(<Home />);
    const brand = screen.getByRole("link", { name: "Vesmo home" });
    expect(brand.querySelector("svg path")?.getAttribute("d")).toBe("M6 16H31L44 50L50 72L56 50L69 16H80L94 30L63 86H37Z");
  });

  it("answers questions in expandable items", () => {
    mockFetch({});
    render(<Home />);
    expect(screen.getByText("Can I get my vCredits back as naira?").closest("details")).not.toBeNull();
  });
});

describe("play button", () => {
  it("is not a link until the store listing exists", () => {
    render(<PlayButton url={undefined} />);
    expect(screen.getByText("Coming soon")).toBeInTheDocument();
    expect(screen.queryByRole("link")).toBeNull();
  });

  it("links to the store listing once set", () => {
    render(<PlayButton url="https://play.google.com/store/apps/details?id=com.techfamz.vesmo" />);
    expect(screen.getByRole("link", { name: /Get it on Google Play/ })).toHaveAttribute(
      "href", "https://play.google.com/store/apps/details?id=com.techfamz.vesmo");
  });
});
