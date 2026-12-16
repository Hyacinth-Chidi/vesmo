"use client";

import type { ReactNode } from "react";
import { openSheet, type SheetName } from "@/lib/sheets";

/** A button that opens a sign-in sheet, optionally coming back to `next` afterwards. */
export function SheetButton({ sheet, next, className, children }: { sheet: SheetName; next?: string; className?: string; children: ReactNode }) {
  return (
    <button type="button" className={className} onClick={() => openSheet(sheet, next)}>
      {children}
    </button>
  );
}

export default SheetButton;
