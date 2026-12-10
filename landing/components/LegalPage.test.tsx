import { describe, expect, it } from "vitest";
import { render, screen, within } from "@testing-library/react";
import LegalPage from "./LegalPage";
import { mockFetch } from "@/test/mockFetch";

const doc = {
  doc: "privacy", title: "Privacy policy", updated_at: "2026-12-10T00:00:00Z", edited: false,
  body: "**The short version:** we keep little.\n\n## Who is responsible\n\nTechfamz.\n\n## What we collect\n\n- Email\n- Name\n\n<script>alert(1)</script>\n\n[bad](javascript:alert(1))",
};

describe("legal page", () => {
  it("renders the saved text with a contents list", async () => {
    const m = mockFetch({ "GET /v1/legal/privacy": { body: doc } });
    render(<LegalPage doc="privacy" />);
    expect(await screen.findByRole("heading", { level: 1, name: "Privacy policy" })).toBeInTheDocument();
    expect(screen.getByText("Last updated 10 December 2026")).toBeInTheDocument();
    expect(screen.getByRole("heading", { level: 2, name: "What we collect" })).toHaveAttribute("id", "what-we-collect");
    const toc = screen.getByRole("navigation", { name: "Contents" });
    expect(within(toc).getByRole("link", { name: "Who is responsible" })).toHaveAttribute("href", "#who-is-responsible");
    expect(within(toc).getByRole("link", { name: "What we collect" })).toHaveAttribute("href", "#what-we-collect");
    expect(m.last("GET /v1/legal/privacy")).toBeDefined();
  });

  it("never runs HTML or script links from the text", async () => {
    mockFetch({ "GET /v1/legal/privacy": { body: doc } });
    const { container } = render(<LegalPage doc="privacy" />);
    await screen.findByRole("heading", { level: 1 });
    expect(container.querySelector("script")).toBeNull();
    expect(screen.getByText("<script>alert(1)</script>")).toBeInTheDocument();
    expect(screen.getByText("bad").closest("a")?.getAttribute("href") ?? "").not.toMatch(/javascript/);
  });

  it("points to support when the page can't load", async () => {
    mockFetch({ "GET /v1/legal/terms": { status: 502, body: {} } });
    render(<LegalPage doc="terms" />);
    expect(await screen.findByText(/This page couldn't load/)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "support@techfamz.com" })).toHaveAttribute("href", "mailto:support@techfamz.com");
  });
});
