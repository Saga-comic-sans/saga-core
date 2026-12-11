import { useEffect, useState } from "react";
import { Button as AriaButton } from "react-aria-components";
import { StackIcon } from "@phosphor-icons/react";
import { Map, MapArc, MapControls, MapGeoJSON, MapMarker, MarkerContent, MarkerLabel, useMap, type MapGeoJSONData } from "@/components/ui/map";
import { LogoMark } from "@/components/brand/logo";
import { Tooltip } from "@/components/ui/overlays";
import { cx } from "@/lib/cx";
import type { Hospital } from "@/mocks/types";

/** Basemap colours mirror tokens.css (MapLibre paint cannot read CSS variables). */
const PALETTE = {
  light: { land: "#F8F8F8", border: "#D8D8D8", admin: "#E8EAE9", link: "#707072", green: "#00D084", home: "#FFFFFF" },
  dark: { land: "#1E2028", border: "#2F3032", admin: "#2A2C33", link: "#A3A3A5", green: "#00D084", home: "#23252D" },
};

function useGeo(path: string) {
  const [data, setData] = useState<MapGeoJSONData | null>(null);
  useEffect(() => {
    let live = true;
    fetch(path)
      .then((r) => r.json())
      .then((d) => live && setData(d))
      .catch(() => {});
    return () => {
      live = false;
    };
  }, [path]);
  return data;
}

/** Offline basemap: Natural Earth countries and wilaya borders shipped with the client. */
function OfflineBasemap({ children }: { children?: React.ReactNode }) {
  const { resolvedTheme } = useMap();
  const c = PALETTE[resolvedTheme];
  const countries = useGeo("/geo/countries.json");
  const wilayas = useGeo("/geo/wilayas.json");
  return (
    <>
      {countries && (
        <MapGeoJSON
          id="countries"
          data={countries}
          interactive={false}
          fillPaint={{ "fill-color": ["case", ["get", "home"], c.home, c.land] }}
          linePaint={{ "line-color": c.border, "line-width": 1 }}
        />
      )}
      {wilayas && <MapGeoJSON id="wilayas" data={wilayas} interactive={false} fillPaint={false} linePaint={{ "line-color": c.admin, "line-width": 0.8 }} />}
      {/* Overlays mount after the basemap so their layers stack on top. */}
      {countries && wilayas && children}
    </>
  );
}

function Links({ hospitals, selected }: { hospitals: Hospital[]; selected: string }) {
  const { resolvedTheme } = useMap();
  const c = PALETTE[resolvedTheme];
  const home = hospitals.find((h) => h.status === "local");
  if (!home) return null;
  const arcs = (s: Hospital["status"]) => hospitals.filter((h) => h.status === s && h.id !== selected).map((h) => ({ id: h.id, from: [home.lng, home.lat] as [number, number], to: [h.lng, h.lat] as [number, number] }));
  const sel = hospitals.find((h) => h.id === selected && h.status !== "offline" && h.status !== "local");
  return (
    <>
      <MapArc id="links-online" data={arcs("online")} curvature={0.25} interactive={false} paint={{ "line-color": c.link, "line-width": 1.25, "line-opacity": 0.8 }} />
      <MapArc id="links-syncing" data={arcs("syncing")} curvature={0.25} interactive={false} paint={{ "line-color": c.link, "line-width": 1.25, "line-dasharray": [3, 3] }} />
      {sel && <MapArc id="links-selected" data={[{ id: sel.id, from: [home.lng, home.lat], to: [sel.lng, sel.lat] }]} curvature={0.25} interactive={false} paint={{ "line-color": c.green, "line-width": 2.5 }} />}
    </>
  );
}

function NodeMarker({ h, selected, onSelect }: { h: Hospital; selected: boolean; onSelect: () => void }) {
  return (
    <MapMarker longitude={h.lng} latitude={h.lat} onClick={onSelect}>
      <MarkerContent>
        {h.status === "local" ? (
          <span className="relative flex size-[30px] items-center justify-center rounded-[9px] bg-card shadow-island">
            <span className="absolute -inset-3 -z-10 rounded-full bg-subtle/80" />
            <span className="absolute inset-0 rounded-[9px] border border-primary/0 animate-sync-pulse" />
            <LogoMark size={18} className="text-foreground" />
          </span>
        ) : (
          <span className="relative flex size-4 items-center justify-center">
            {selected && <span className="absolute -inset-2 rounded-full border-2 border-primary" />}
            {h.status === "syncing" && <span className="absolute -inset-1.5 animate-spin rounded-full border border-dashed border-foreground [animation-duration:4s]" />}
            <span
              className={cx(
                "size-3.5 rounded-full ring-[2.5px] ring-card",
                h.status === "online" && "bg-primary",
                h.status === "syncing" && "bg-foreground",
                h.status === "offline" && "bg-card ring-0 border-2 border-faint-foreground",
              )}
            />
          </span>
        )}
        <MarkerLabel position={h.status === "local" ? "bottom" : "top"} className="mb-1.5 mt-2.5">
          <span className={cx("rounded-[6px] px-1.5 py-0.5 text-chip shadow-field glass-strong", h.status === "offline" && "text-faint-foreground")}>
            {h.status === "local" ? `${h.name} · you` : h.name}
          </span>
        </MarkerLabel>
      </MarkerContent>
    </MapMarker>
  );
}

/** Fly to the selected hospital when it changes. */
function FlyTo({ h }: { h?: Hospital }) {
  const { map, isLoaded } = useMap();
  useEffect(() => {
    if (map && isLoaded && h) map.easeTo({ center: [h.lng + 1.2, h.lat - 0.2], duration: 800 });
  }, [map, isLoaded, h]);
  return null;
}

/** The SAGA network on mapcn/MapLibre (Figma: Network map). */
export function NetworkMap({ hospitals, selected, onSelect, children }: { hospitals: Hospital[]; selected: string; onSelect: (id: string) => void; children?: React.ReactNode }) {
  const [streets, setStreets] = useState(false);
  return (
    <Map
      className={cx("bg-map-water", streets && "bg-muted")}
      center={[3.2, 35.3]}
      zoom={5.35}
      minZoom={3.5}
      maxZoom={11}
      attributionControl={false}
      {...(streets ? {} : { blank: true })}
    >
      {streets ? <Links hospitals={hospitals} selected={selected} /> : (
        <OfflineBasemap>
          <Links hospitals={hospitals} selected={selected} />
        </OfflineBasemap>
      )}
      {hospitals.map((h) => (
        <NodeMarker key={h.id} h={h} selected={h.id === selected} onSelect={() => onSelect(h.id)} />
      ))}
      <FlyTo h={hospitals.find((h) => h.id === selected)} />
      <MapControls position="top-right" showZoom showLocate={false} showFullscreen className="top-4 right-4" />
      <div className="absolute right-4 top-[148px] z-10">
        <Tooltip content={streets ? "Use the offline basemap" : "Show streets (needs internet)"} placement="left">
          <AriaButton aria-label="Switch basemap" aria-pressed={streets} onPress={() => setStreets((s) => !s)} className={cx("glass glass-specular flex size-10 items-center justify-center rounded-full outline-none data-[focus-visible]:outline-2 data-[focus-visible]:outline-ring", streets && "text-primary")}>
            <StackIcon size={18} />
          </AriaButton>
        </Tooltip>
      </div>
      {children}
      <span className="absolute bottom-2 right-4 z-10 text-[10px] text-faint-foreground">{streets ? "© OpenStreetMap · CARTO" : "Natural Earth"} · MapLibre · mapcn</span>
    </Map>
  );
}
