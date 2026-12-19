import { api } from "@/lib/api";
import { shapes } from "@/lib/geo";
import { RegionMap, type Area } from "./region-map";

export async function ScoreMap({ areas, label }: { areas: Area[]; label: string }) {
  const { features } = await api.geo();
  const map = shapes(features);
  return <RegionMap {...map} areas={areas} label={label} />;
}
