import { beforeEach, describe, expect, it, vi } from "vitest";
import { KORAPAY_SCRIPT, openKorapay, type Popup } from "@/lib/korapay";

type Options = Record<string, unknown> & { onSuccess(): void; onFailed(): void; onClose(): void; onPending(): void };

const popup: Popup = {
  key: "pk_test_abc",
  reference: "VSM-1",
  amount_minor: 700000,
  currency: "NGN",
  customer: { name: "Ada Obi", email: "ada@example.com" },
  notification_url: "https://vesmo.techfamz.com/v1/webhooks/korapay",
};

/** A stand-in for Korapay's script: records the options each initialize call gets. */
function fakeKorapay() {
  const opened: Options[] = [];
  vi.stubGlobal("Korapay", { initialize: vi.fn((o: Options) => opened.push(o)) });
  return opened;
}

const scripts = () => document.querySelectorAll(`script[src="${KORAPAY_SCRIPT}"]`);

beforeEach(() => scripts().forEach((s) => s.remove()));

describe("openKorapay", () => {
  it("is Korapay's Checkout Standard script", () => {
    expect(KORAPAY_SCRIPT).toBe("https://korablobstorage.blob.core.windows.net/modal-bucket/korapay-collections.min.js");
  });

  it("opens the pop-up with the payment's details and the amount in whole units", async () => {
    const opened = fakeKorapay();
    const done = openKorapay(popup, 2);
    await vi.waitFor(() => expect(opened).toHaveLength(1));
    expect(opened[0]).toMatchObject({
      key: "pk_test_abc",
      reference: "VSM-1",
      amount: 7000,
      currency: "NGN",
      customer: { name: "Ada Obi", email: "ada@example.com" },
      notification_url: "https://vesmo.techfamz.com/v1/webhooks/korapay",
    });
    opened[0].onSuccess();
    await expect(done).resolves.toBe("success");

    const usd = openKorapay({ ...popup, amount_minor: 499, currency: "USD" }, 2);
    await vi.waitFor(() => expect(opened).toHaveLength(2));
    expect(opened[1].amount).toBe(4.99);
    opened[1].onClose();
    await expect(usd).resolves.toBe("closed");

    const cfa = openKorapay({ ...popup, amount_minor: 5000, currency: "XOF" }, 0);
    await vi.waitFor(() => expect(opened).toHaveLength(3));
    expect(opened[2].amount).toBe(5000);
    opened[2].onClose();
    await expect(cfa).resolves.toBe("closed");
  });

  it("reports a failed card only once the pop-up closes, so a later success still counts", async () => {
    const opened = fakeKorapay();
    const failed = openKorapay(popup, 2);
    await vi.waitFor(() => expect(opened).toHaveLength(1));
    opened[0].onFailed();
    opened[0].onClose();
    await expect(failed).resolves.toBe("failed");

    const retried = openKorapay(popup, 2);
    await vi.waitFor(() => expect(opened).toHaveLength(2));
    opened[1].onFailed();
    opened[1].onSuccess();
    opened[1].onClose();
    await expect(retried).resolves.toBe("success");
  });

  it("treats a pending bank transfer like a success, to be checked with the server", async () => {
    const opened = fakeKorapay();
    const done = openKorapay(popup, 2);
    await vi.waitFor(() => expect(opened).toHaveLength(1));
    opened[0].onPending();
    await expect(done).resolves.toBe("success");
  });

  it("loads Korapay's script once, only when a pop-up is asked for", async () => {
    expect(scripts()).toHaveLength(0);
    const done = openKorapay(popup, 2);
    expect(scripts()).toHaveLength(1);

    const opened = fakeKorapay();
    scripts()[0].dispatchEvent(new Event("load"));
    await vi.waitFor(() => expect(opened).toHaveLength(1));
    opened[0].onClose();
    await expect(done).resolves.toBe("closed");

    const again = openKorapay(popup, 2);
    await vi.waitFor(() => expect(opened).toHaveLength(2));
    expect(scripts()).toHaveLength(1);
    opened[1].onClose();
    await again;
  });

  it("rejects when the script can't load, and tries again next time", async () => {
    const first = openKorapay(popup, 2);
    scripts()[0].dispatchEvent(new Event("error"));
    await expect(first).rejects.toThrow();
    expect(scripts()).toHaveLength(0);

    void openKorapay(popup, 2).catch(() => {});
    expect(scripts()).toHaveLength(1);
  });
});
