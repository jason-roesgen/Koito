import { useEffect, useState } from "react";
import { useSearchParams } from "react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { apiFetch, deleteListen, type Listen, type PaginatedResponse } from "api/api";
import { fetchAnalytics, type AnalyticsHistory } from "api/analytics";
import { useAppContext } from "~/providers/AppProvider";
import ListensTable from "~/components/ListensTable";
import ChartLayout from "./ChartLayout";

const emptyPage: PaginatedResponse<Listen> = {
  items: [], current_page: 1, total_record_count: 0, items_per_page: 100, has_next_page: false,
};

export default function Listens() {
  const { analytics } = useAppContext();
  const [search, setSearch] = useSearchParams();
  const [scope, setScope] = useState<string>();
  const [deleteError, setDeleteError] = useState("");
  const client = useQueryClient();
  const personal = analytics.current.id !== "legacy";
  const scopeKey = `${analytics.key ?? ""}:${analytics.current.id}`;
  const changing = scope !== undefined && scope !== scopeKey;
  useEffect(() => {
    if (!analytics.ready) return;
    if (changing) {
      setSearch(previous => {
        const next = new URLSearchParams(previous);
        next.set("page", "1");
        return next;
      }, { replace: true });
    }
    setScope(scopeKey);
    setDeleteError("");
  }, [analytics.ready, scopeKey, changing, setSearch]);

  const filters = new URLSearchParams();
  for (const key of ["period", "year", "month", "week", "from", "to", "artist_id", "album_id", "track_id", "page", "limit", "tz"]) {
    const value = search.get(key);
    if (value) filters.set(key, value);
  }
  if (![...filters.keys()].some(key => ["period", "year", "month", "week", "from", "to"].includes(key))) {
    filters.set("period", "day");
  }
  if (personal && search.get("order") === "asc") filters.set("order", "asc");

  const query = useQuery<PaginatedResponse<Listen>>({
    queryKey: personal
      ? ["analytics", "history", analytics.key, analytics.current.id, filters.toString()]
      : ["listens-history", filters.toString()],
    enabled: analytics.ready && !changing,
    queryFn: ({ signal }) => personal
      ? fetchAnalytics<AnalyticsHistory>("history", analytics.current, filters, signal)
      : apiFetch<PaginatedResponse<Listen>>("/apis/web/v1/listens", Object.fromEntries(filters), signal),
  });

  async function handleDelete(listen: Listen) {
    setDeleteError("");
    try {
      const result = await deleteListen(listen);
      if (!result.ok) throw new Error();
      await Promise.all(["analytics", "stats", "last-listens", "listens-history", "listen-activity"].map(key =>
        client.invalidateQueries({ queryKey: [key] })));
    } catch {
      setDeleteError("Could not delete this listen.");
    }
  }

  return (
    <ChartLayout
      title="Last Played"
      initialData={query.data ?? emptyPage}
      endpoint="listens"
      managed
      serverCalendar={personal}
      render={({ data, page, onNext, onPrev }) => (
        <div className="flex flex-col gap-4 text-sm md:text-base w-11/12 max-w-[1000px]">
          <div className="flex flex-wrap gap-3 items-center">
            <p>{analytics.current.label}</p>
            {personal && (
              <label>
                Order{" "}
                <select value={search.get("order") === "asc" ? "asc" : "desc"} onChange={event => {
                  const next = new URLSearchParams(search);
                  next.set("order", event.target.value);
                  next.set("page", "1");
                  setSearch(next);
                }}>
                  <option value="desc">Newest first</option>
                  <option value="asc">Oldest first</option>
                </select>
              </label>
            )}
          </div>
          {deleteError && <p role="alert">{deleteError}</p>}
          {changing || query.isPending ? <p role="status">Loading listens…</p>
            : query.isError ? <p role="alert">{query.error.message}</p>
            : (
              <>
                <p>{data.total_record_count.toLocaleString()} listens · Page {page}</p>
                <nav aria-label="Listening history pages" className="flex gap-4">
                  <button className="default" onClick={onPrev} disabled={page <= 1}>Previous</button>
                  <button className="default" onClick={onNext} disabled={!data.has_next_page}>Next</button>
                </nav>
                {data.items.length === 0 ? <p>No listens match this source and period.</p>
                  : <ListensTable listens={data.items} onDelete={handleDelete} />}
              </>
            )}
        </div>
      )}
    />
  );
}
