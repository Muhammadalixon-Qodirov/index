import { api } from "@/lib/api";
import { shapes } from "@/lib/geo";
import { RegionMap, type Area } from "./region-map";

export async function ScoreMap({ areas, label, relief }: { areas: Area[]; label: string; relief?: boolean }) {
  const { features } = await api.geo();
  // Hajmli xaritada kontur ko'p marta chiziladi, shuning uchun mayda burilishlar tashlab yuboriladi.
  const map = shapes(features, 800, relief ? 1.2 : 0);
  return <RegionMap {...map} areas={areas} label={label} relief={relief} />;
}
