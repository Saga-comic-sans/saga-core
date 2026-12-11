import { useEffect, useRef } from "react";
import { useQueryClient, type QueryKey } from "@tanstack/react-query";
import { useLiveStatus } from "@/shared/stores/live-store";

/** Event names the node sends on GET /api/v1/events, each with data `{id}`. */
export const SERVER_EVENTS = ["notification", "patient", "resource", "request", "sync"] as const;
export type ServerEvent = (typeof SERVER_EVENTS)[number];

/** Which query keys each event refreshes; "sync" always refreshes everything. */
export type ServerEventKeys = Partial<Record<Exclude<ServerEvent, "sync">, readonly QueryKey[]>>;

const FIRST_RETRY_MS = 1_000;
const MAX_RETRY_MS = 30_000;

/**
 * Opens one EventSource for this tab and turns each event into a query invalidation. When the
 * stream drops (node restart, network), it reconnects with backoff and refetches everything once
 * it is back, since events sent meanwhile were missed. The state is in useLiveStatus for the header.
 */
export function useServerEvents(keys: ServerEventKeys) {
  const qc = useQueryClient();
  const setStatus = useLiveStatus((s) => s.setStatus);
  const keysRef = useRef(keys);
  useEffect(() => {
    keysRef.current = keys;
  });

  useEffect(() => {
    let source: EventSource | undefined;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let delay = FIRST_RETRY_MS;
    let missed = false;
    let stopped = false;

    const connect = () => {
      source = new EventSource("/api/v1/events", { withCredentials: true });
      source.onopen = () => {
        delay = FIRST_RETRY_MS;
        setStatus("live");
        if (missed) {
          missed = false;
          qc.invalidateQueries();
        }
      };
      for (const name of SERVER_EVENTS) {
        source.addEventListener(name, () => {
          if (name === "sync") {
            qc.invalidateQueries();
            return;
          }
          for (const queryKey of keysRef.current[name] ?? []) qc.invalidateQueries({ queryKey });
        });
      }
      // The browser would retry on its own at a fixed pace; close and retry with backoff instead.
      source.onerror = () => {
        source?.close();
        missed = true;
        setStatus("offline");
        if (stopped) return;
        timer = setTimeout(connect, delay);
        delay = Math.min(delay * 2, MAX_RETRY_MS);
      };
    };

    connect();
    return () => {
      stopped = true;
      clearTimeout(timer);
      source?.close();
    };
  }, [qc, setStatus]);
}
