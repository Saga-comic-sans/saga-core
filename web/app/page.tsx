import { Suspense } from "react";
import { connection } from "next/server";
import styles from "./page.module.css";

type Health = { hospital_id: string; db: string; nats: string };

type Result =
  | { ok: true; status: number; health: Health }
  | { ok: false; error: string };

// Server-only: NODE_API_URL points at this hospital's node inside its Docker
// network (e.g. http://node-a:8080), so it is read at request time, never baked
// into the client bundle.
async function getHealth(): Promise<Result> {
  await connection(); // render per request: health is live data
  const base = process.env.NODE_API_URL ?? "http://localhost:8080";
  try {
    const res = await fetch(`${base}/healthz`, {
      cache: "no-store",
      signal: AbortSignal.timeout(3000),
    });
    return { ok: true, status: res.status, health: (await res.json()) as Health };
  } catch (err) {
    return { ok: false, error: `${base}/healthz unreachable: ${String(err)}` };
  }
}

function Badge({ value }: { value: string }) {
  const ok = value === "ok";
  return <span className={ok ? styles.ok : styles.bad}>{value}</span>;
}

async function NodeHealth() {
  const r = await getHealth();
  if (!r.ok) {
    return <p className={styles.bad}>{r.error}</p>;
  }
  const { health } = r;
  return (
    <dl className={styles.grid}>
      <dt>Hospital</dt>
      <dd>
        <code>{health.hospital_id}</code>
      </dd>
      <dt>Database</dt>
      <dd>
        <Badge value={health.db} />
      </dd>
      <dt>NATS leaf</dt>
      <dd>
        <Badge value={health.nats} />
      </dd>
      <dt>HTTP</dt>
      <dd>{r.status}</dd>
    </dl>
  );
}

export default function Home() {
  return (
    <main className={styles.page}>
      <h1>saga node</h1>
      <Suspense fallback={<p>Checking node health…</p>}>
        <NodeHealth />
      </Suspense>
    </main>
  );
}
