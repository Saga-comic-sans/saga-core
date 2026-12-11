import { useEffect, useRef } from "react";
import { useQueryClient, type QueryKey } from "@tanstack/react-query";
import { useLiveStatus } from "@/shared/stores/live-store";

export const SERVER_EVENTS = ["notification", "patient", "resource", "request", "workflow", "sync"] as const;
export type ServerEvent = (typeof SERVER_EVENTS)[number];

export type ServerEventKeys = Partial<Record<Exclude<ServerEvent, "sync">, readonly QueryKey[]>>;

const FIRST_RETRY_MS = 1_000;
const MAX_RETRY_MS = 30_000;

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
