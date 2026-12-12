import type { ReactNode } from "react";
import { cx } from "@/lib/cx";
import { ALGERIA, NEIGHBOURS } from "../lib/geo";
import { arc, arcMid, HOME, HOSPITALS, PEERS, type DemoHospital } from "../lib/demo-network";

export interface LandingMapProps {
  viewBox: string;
  selected: string;
  isDown: (id: string) => boolean;
  /** Pointer shortcut; the hospital list is the keyboard and screen-reader path. */
  onSelect: (id: string) => void;
  /** Small screens: only this node's and the selected label, drawn larger so they stay readable. */
  isCompact?: boolean;
  className?: string;
  children?: ReactNode;
}

/** Labels set under the pin where the label above would collide with a neighbour. */
const BELOW = new Set(["setif", "laghouat"]);

const pinClass: Record<DemoHospital["status"], string> = {
  local: "fill-primary stroke-card",
  online: "fill-primary stroke-card",
  syncing: "fill-foreground stroke-card",
  offline: "fill-card stroke-faint-foreground",
};

/** The dashboard's network map in SVG: dark land, light water, sync arcs from this node, pins, labels. */
export function LandingMap({ viewBox, selected, isDown, onSelect, isCompact = false, className, children }: LandingMapProps) {
  return (
    <svg viewBox={viewBox} preserveAspectRatio="xMidYMin slice" className={cx("block size-full select-none", className)} aria-hidden>
      <rect x="-900" y="-500" width="3000" height="2000" className="fill-map-water" />
      <path d={NEIGHBOURS} className="fill-foreground/90 stroke-map-water" strokeWidth="1.5" />
      <path d={ALGERIA} className="fill-foreground stroke-map-water" strokeWidth="1.5" />

      {PEERS.map((h) => {
        const isSelected = h.id === selected;
        const down = isDown(h.id);
        return (
          <path
            key={h.id}
            data-link={h.id}
            d={arc(h)}
            pathLength={1}
            fill="none"
            strokeWidth={isSelected ? 3 : 1.6}
            strokeDasharray={down || h.status === "syncing" ? "0.02 0.02" : undefined}
            className={cx(
              "transition-[stroke,opacity] duration-300",
              isSelected && !down ? "stroke-primary" : down ? "stroke-faint-foreground" : "stroke-muted-foreground",
              down && "opacity-60",
            )}
          />
        );
      })}

      {PEERS.filter((h) => !isDown(h.id) && h.status === "online").map((h) => (
        <circle key={h.id} data-traffic={h.id} r="4" className="fill-card" opacity="0" />
      ))}

      {PEERS.filter((h) => isDown(h.id)).map((h) => {
        const [x, y] = arcMid(h);
        return (
          <g key={h.id} data-break={h.id} transform={`translate(${x} ${y})`}>
            <circle r="13" className="fill-card stroke-border" strokeWidth="1.5" />
            <path d="M-5 -5 L5 5 M5 -5 L-5 5" className="stroke-foreground" strokeWidth="2.2" strokeLinecap="round" />
          </g>
        );
      })}

      {HOSPITALS.map((h) => (
        <g key={h.id} data-pin={h.id} transform={`translate(${h.x} ${h.y})`} onClick={() => onSelect(h.id)} className="cursor-pointer">
          <circle r="30" fill="transparent" />
          {h.id === selected ? <circle data-ring r="17" className="fill-none stroke-primary" strokeWidth="3" /> : null}
          {h.id === HOME.id ? (
            <>
              <circle r="26" className="fill-card/15" />
              <rect x="-15" y="-15" width="30" height="30" rx="8" className="fill-card" />
              <rect x="-7" y="-7" width="14" height="14" rx="3" className="fill-primary" />
            </>
          ) : (
            <circle r="9" strokeWidth="4" className={pinClass[h.status]} />
          )}
          {isCompact && h.id !== HOME.id && h.id !== selected ? null : (
          <g data-label={h.id} transform={`translate(0 ${(h.id === HOME.id ? 38 : BELOW.has(h.id) ? 32 : -32) * (isCompact ? 1.7 : 1)}) scale(${isCompact ? 1.7 : 1})`}>
            <rect x={-(h.name.length * 6.4 + 14)} y="-17" width={h.name.length * 12.8 + 28} height="34" rx="7" className={cx("stroke-border", h.id === selected ? "fill-primary" : "fill-card")} />
            <text textAnchor="middle" dominantBaseline="central" className={cx("font-sans text-[20px] font-medium", h.id === selected ? "fill-primary-foreground" : "fill-foreground")}>
              {h.name}
            </text>
          </g>
          )}
        </g>
      ))}

      {children}
    </svg>
  );
}
