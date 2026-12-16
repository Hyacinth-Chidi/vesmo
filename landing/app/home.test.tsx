import { describe, expect, it } from "vitest";
import { render, screen, within } from "@testing-library/react";
import Home from "./page";
import { metadata } from "./layout";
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
    const paths = [...brand.querySelectorAll("svg path")].map((p) => p.getAttribute("d"));
    expect(paths).toEqual(["M31 14H58.5Q60.5 14 62 15.5L76.5 30Q78 31.5 78 33.5V77Q78 86 69 86H31Q22 86 22 77V23Q22 14 31 14Z", "M34.79 46.04H43.29L47.71 57.6L49.75 65.08L51.79 57.6L56.21 46.04H59.95L64.71 50.8L54.17 69.84H45.33Z"]);
    expect(brand.querySelector("svg rect")).not.toBeNull(); // the chip frame
  });

  it("answers questions in expandable items", () => {
    mockFetch({});
    render(<Home />);
    expect(screen.getByText("Can I get my vCredits back as cash?").closest("details")).not.toBeNull();
    expect(screen.queryByText(/as naira/)).toBeNull();
  });

  it("describes Vesmo to search engines without tying it to one currency", () => {
    expect(metadata.description).toBe(
      "Get SMS verification codes for WhatsApp, Telegram and 1,600 more apps. Pay in your own currency; if no code comes, your vCredits come back.");
  });

  it("speaks to customers in every country, not only Nigeria", () => {
    mockFetch({});
    render(<Home />);
    expect(screen.getByText("Local")).toBeInTheDocument();
    expect(screen.getByText("pay in your currency")).toBeInTheDocument();
    expect(screen.queryByText("pay in naira")).toBeNull();
    expect(screen.getByText(
      "Open the Wallet tab and buy a vCredit pack through Korapay, by card, bank transfer or mobile money depending on your country. " +
      "Prices are in your local currency where Korapay supports it, otherwise in US dollars.")).toBeInTheDocument();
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
