import { describe, expect, it } from "vitest";
import { shouldRetry } from "./queryClient";

describe("shouldRetry", () => {
  it("retries network failures and server errors, at most twice", () => {
    expect(shouldRetry(0, { status: 0 })).toBe(true);
    expect(shouldRetry(1, { status: 503 })).toBe(true);
    expect(shouldRetry(2, { status: 503 })).toBe(false);
  });

  it("never retries the API saying no", () => {
    for (const status of [400, 401, 404, 409, 423, 429]) expect(shouldRetry(0, { status })).toBe(false);
  });

  it("does not retry errors without a status", () => {
    expect(shouldRetry(0, new Error("boom"))).toBe(false);
    expect(shouldRetry(0, null)).toBe(false);
  });
});
