"""K1–K4 toifalarini izohlash: hudud nega shu toifada, chegaraga qanchalik yaqin, kimga o'xshaydi."""

from __future__ import annotations

import numpy as np
from sklearn.cluster import AgglomerativeClustering
from sklearn.metrics import adjusted_rand_score, silhouette_score

from .data import Panel


def assign(value: float, clusters: list[tuple[str, float | None]]) -> str:
    for code, low in clusters:
        if low is None or value >= low:
            return code
    return clusters[-1][0]


def profile(p: Panel) -> tuple[list[tuple[int, str, dict]], dict]:
    """(hudud, klaster, izoh) ro'yxati va umumiy sifat ko'rsatkichlari."""
    last = p.scores[:, :, -1]
    used = np.isfinite(last).all(axis=1)
    codes = [d for d, ok in zip(p.directions, used, strict=True) if ok]
    s = last[used].T  # [hudud, yo'nalish]
    gap = s - s.mean(axis=0)
    z = gap / np.where(s.std(axis=0) > 0, s.std(axis=0), 1)
    dist = np.linalg.norm(z[:, None] - z[None], axis=2)
    value = p.hithi[:, -1]
    labels = [assign(v, p.clusters) for v in value]
    bounds = [(c, low) for c, low in p.clusters if low is not None]
    usual = float(np.median(np.abs(np.diff(p.hithi, axis=1))))  # odatdagi yillik o'zgarish

    rows = []
    for r, soato in enumerate(p.regions):
        code, low = min(bounds, key=lambda b: abs(value[r] - b[1]))
        margin = float(value[r] - low)
        # Kuchli tomon — respublika o'rtachasidan yuqori, zaif tomon — past yo'nalishlar.
        order = np.argsort(-gap[r])

        def item(j: int, r: int = r) -> dict:
            return {"direction": codes[j], "score": float(s[r, j]), "gap": float(gap[r, j])}

        rows.append((soato, labels[r], {
            "hithi": float(value[r]),
            "nearest_boundary": {"cluster": code, "value": low, "margin": margin},
            "borderline": abs(margin) <= usual,
            "strengths": [item(j) for j in order[:3] if gap[r, j] > 0],
            "weaknesses": [item(j) for j in order[::-1][:3] if gap[r, j] < 0],
            "similar": [p.regions[j] for j in np.argsort(dist[r]) if j != r][:3],
        }))

    # Toifalar yo'nalishlar bo'yicha tabiiy guruhlarga qanchalik mos — interfeysda izoh uchun.
    natural = AgglomerativeClustering(n_clusters=len(p.clusters)).fit_predict(z)
    metrics = {
        "usual_yearly_change": usual,
        "agreement_with_natural_groups": float(adjusted_rand_score(labels, natural)),
        "silhouette_natural": float(silhouette_score(z, natural)),
        "silhouette_official": float(silhouette_score(z, labels)) if 1 < len(set(labels)) < len(labels) else None,
    }
    return rows, metrics
