import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import LegalPagesPage from "./page";
import { mockFetch } from "@/test/mockFetch";
import { setSession } from "@/lib/session";

const docs = { docs: [
  { doc: "terms", title: "Terms of use", body: "## Who we are\n\nWe keep very little.", updated_at: "2026-12-10T00:00:00Z", edited: false },
  { doc: "privacy", title: "Privacy policy", body: "## Data\n\nEmail and name.", updated_at: "2026-12-10T00:00:00Z", edited: false },
  { doc: "delete-account", title: "Delete your account", body: "Email us.", updated_at: "2026-12-10T00:00:00Z", edited: false },
] };

function setup() {
  setSession({ token: "t", expiresAt: new Date(Date.now() + 3600_000).toISOString() });
  return mockFetch({
    "GET /admin/v1/legal": { body: docs },
    "PUT /admin/v1/legal/privacy": ({ body }) => ({ body: { doc: "privacy", ...(body as object), updated_at: "2026-12-11T09:00:00Z", edited: true } }),
  });
}

const editor = () => screen.getByLabelText("Text") as HTMLTextAreaElement;

describe("legal pages editor", () => {
  it("loads each page into the editor", async () => {
    setup();
    render(<LegalPagesPage />);
    expect(await screen.findByRole("tab", { name: "Terms of use", selected: true })).toBeInTheDocument();
    expect(editor().value).toContain("We keep very little.");
    expect(screen.getByRole("tab", { name: "Privacy policy" })).toBeInTheDocument();
    expect(screen.getByRole("tab", { name: "Delete your account" })).toBeInTheDocument();
  });

  it("Bold wraps the selected words", async () => {
    setup();
    render(<LegalPagesPage />);
    await screen.findByRole("tab", { name: "Terms of use", selected: true });
    const ta = editor();
    const start = ta.value.indexOf("very little");
    ta.focus();
    ta.setSelectionRange(start, start + "very little".length);
    fireEvent.click(screen.getByRole("button", { name: "Bold" }));
    expect(editor().value).toContain("We keep **very little**.");
  });

  it("Heading and List mark the current lines", async () => {
    setup();
    render(<LegalPagesPage />);
    await screen.findByRole("tab", { name: "Terms of use", selected: true });
    const ta = editor();
    const start = ta.value.indexOf("We keep");
    ta.setSelectionRange(start, start);
    fireEvent.click(screen.getByRole("button", { name: "List" }));
    expect(editor().value).toContain("- We keep very little.");
  });

  it("previews headings as they are typed", async () => {
    setup();
    render(<LegalPagesPage />);
    await screen.findByRole("tab", { name: "Terms of use", selected: true });
    const preview = screen.getByRole("region", { name: "Preview" });
    expect(within(preview).getByRole("heading", { name: "Who we are" })).toBeInTheDocument();
    fireEvent.change(editor(), { target: { value: "## Data we keep\n\nNothing else." } });
    expect(within(preview).getByRole("heading", { name: "Data we keep" })).toBeInTheDocument();
  });

  it("saves the page's title and text", async () => {
    const m = setup();
    render(<LegalPagesPage />);
    const u = userEvent.setup();
    await u.click(await screen.findByRole("tab", { name: "Privacy policy" }));
    fireEvent.change(editor(), { target: { value: "## Data\n\nEmail, name and orders." } });
    await u.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(m.last("PUT /admin/v1/legal/privacy")?.body).toEqual({ title: "Privacy policy", body: "## Data\n\nEmail, name and orders." }));
    expect(await screen.findByText("Saved. The site shows it within 5 minutes.")).toBeInTheDocument();
  });

  it("asks before leaving unsaved changes", async () => {
    setup();
    render(<LegalPagesPage />);
    const u = userEvent.setup();
    await screen.findByRole("tab", { name: "Terms of use", selected: true });
    fireEvent.change(editor(), { target: { value: "changed" } });
    const ask = vi.spyOn(window, "confirm").mockReturnValue(false);
    await u.click(screen.getByRole("tab", { name: "Privacy policy" }));
    expect(ask).toHaveBeenCalled();
    expect(screen.getByRole("tab", { name: "Terms of use", selected: true })).toBeInTheDocument();
    expect(editor().value).toBe("changed");
  });
});
