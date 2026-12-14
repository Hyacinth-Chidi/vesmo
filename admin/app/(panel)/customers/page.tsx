"use client";

import { Suspense, useState, type FormEvent } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { usePaged } from "@/lib/hooks";
import { formatDate } from "@/lib/money";
import { VAmount } from "@/components/VCoin";
import { withQuery } from "@/lib/url";
import type { UserRow } from "@/lib/types";
import ListView from "@/components/ListView";
import { Badge, Button, ErrorBanner, PageHeader } from "@/components/ui";
import { ListSkeleton } from "@/components/Skeleton";

function CustomersView() {
  const router = useRouter();
  const q = useSearchParams().get("q") ?? "";
  const [text, setText] = useState(q);
  const list = usePaged<UserRow>(withQuery("/users", { q }), "users");

  function search(e: FormEvent) {
    e.preventDefault();
    router.replace(withQuery("/customers", { q: text.trim() }));
  }

  return (
    <>
      <PageHeader title="Customers" />
      <form onSubmit={search} className="mb-4 flex gap-2">
        <input type="search" className="input min-w-0" placeholder="Email or name" aria-label="Search customers"
          value={text} onChange={(e) => setText(e.target.value)} />
        <Button type="submit">Search</Button>
      </form>
      <ErrorBanner error={list.error} onRetry={list.reload} />
      {list.firstLoad ? <ListSkeleton /> : (
        <ListView<UserRow>
          rows={list.items}
          empty="No customers match."
          href={(u) => `/customers/view?id=${u.id}`}
          columns={[
            { header: "Email", primary: true, cell: (u) => u.email },
            { header: "Name", cell: (u) => u.name || "—" },
            { header: "Balance", cell: (u) => <span data-tone={u.balance < 0 ? "red" : undefined} className={u.balance < 0 ? "text-[var(--red)]" : ""}><VAmount value={u.balance} /></span> },
            { header: "Status", cell: (u) => (
              <span className="inline-flex gap-1">
                {u.email_verified ? <Badge tone="green">verified</Badge> : <Badge tone="grey">not verified</Badge>}
                {u.blocked && <Badge tone="red">blocked</Badge>}
              </span>
            ) },
            { header: "Joined", cell: (u) => formatDate(u.created_at) },
          ]}
        />
      )}
      {list.hasMore && (
        <div className="mt-4 text-center"><Button busy={list.loading} onClick={list.loadMore}>Load more</Button></div>
      )}
    </>
  );
}

export default function CustomersPage() {
  return <Suspense><CustomersView /></Suspense>;
}
