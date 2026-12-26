import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import fixture from "@/test/fixtures/catalog.json";
import { mockFetch } from "@/test/mockFetch";
import type { CatalogExport } from "@/lib/catalog";
import { forgetLivePrices } from "@/lib/livePrices";
import { SessionProvider } from "@/lib/session";
import { CheapestCountry, LivePrice } from "@/components/LivePrice";
import { BuyRows } from "@/components/seo/BuyRows";

vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn(), prefetch: vi.fn() }) }));

const catalog = fixture as CatalogExport;
/** Since the build: WhatsApp in Nigeria went from 99 to 6, and the United States became its cheapest country at 5. */
const today: CatalogExport = {
  ...catalog,
  listings: catalog.listings.map((l) =>
    l.service !== "whatsapp" ? l : l.country === "nigeria" ? { ...l, credits: 6 } : l.country === "usa" ? { ...l, credits: 5 } : l,
  ),
};

beforeEach(() => forgetLivePrices());

describe("LivePrice", () => {
  it("shows the build's price, then today's", async () => {
    mockFetch({ "GET /v1/catalog/export": { body: today } });
    render(
      <p>
        <span data-testid="app">
          <LivePrice app="whatsapp" initial={99} />
        </span>
        <span data-testid="country">
          <LivePrice country="nigeria" initial={99} />
        </span>
        <span data-testid="where">
          <CheapestCountry app="whatsapp" initial="Nigeria" />
        </span>
      </p>,
    );
    expect(screen.getByTestId("app")).toHaveTextContent("V 99");
    await waitFor(() => expect(screen.getByTestId("app")).toHaveTextContent("V 5"));
    expect(screen.getByTestId("country")).toHaveTextContent("V 6");
    expect(screen.getByTestId("where")).toHaveTextContent("United States");
  });

  it("keeps the build's price when the server can't answer", async () => {
    const m = mockFetch({});
    render(
      <span data-testid="app">
        <LivePrice app="whatsapp" initial={99} />
      </span>,
    );
    await waitFor(() => expect(m.calls).toHaveLength(1));
    expect(screen.getByTestId("app")).toHaveTextContent("V 99");
  });
});

describe("BuyRows", () => {
  it("each Buy button shows today's price", async () => {
    mockFetch({ "GET /v1/catalog/export": { body: today } });
    render(
      <SessionProvider>
        <BuyRows
          rows={[
            { key: "nigeria", service: "whatsapp", country: "nigeria", name: "Nigeria", credits: 99, flag: "ng" },
            { key: "england", service: "whatsapp", country: "england", name: "United Kingdom", credits: 450, flag: "gb" },
          ]}
        />
      </SessionProvider>,
    );
    const nigeria = screen.getByText("Nigeria").closest("li") as HTMLElement;
    expect(await within(nigeria).findByRole("button", { name: "Buy for V 6" })).toBeInTheDocument();
    const uk = screen.getByText("United Kingdom").closest("li") as HTMLElement;
    expect(within(uk).getByRole("button", { name: "Buy for V 450" })).toBeInTheDocument();
  });
});
