import { keepPreviousData, queryOptions, useQuery } from "@tanstack/react-query";
import { useDebounced } from "../hooks/use-debounced";
import { MIN_QUERY } from "../types";
import { searchKeys } from "./keys";
import { searchService } from "./service";

export const SEARCH_DEBOUNCE_MS = 150;

export const searchQueryOptions = (q: string, dept: string) =>
  queryOptions({
    queryKey: searchKeys.results(q, dept),
    queryFn: ({ signal }) => searchService.search(q, dept, signal),
    enabled: q.length >= MIN_QUERY,
    // Keep the previous hits on screen while the next ones load, so the list does not flash empty.
    placeholderData: keepPreviousData,
    staleTime: 10_000,
  });

/** Hits for what the user typed, debounced; `isPending` is true from typing until the answer lands. */
export function useSearchHits(typed: string, dept: string) {
  const q = useDebounced(typed.trim(), SEARCH_DEBOUNCE_MS);
  const query = useQuery(searchQueryOptions(q, dept));
  const waiting = typed.trim() !== q || query.isFetching;
  return { hits: q.length >= MIN_QUERY ? query.data : undefined, isFetching: waiting && typed.trim().length >= MIN_QUERY, isError: query.isError };
}
