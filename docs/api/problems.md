# API xato turlari

Barcha xatolar [RFC 9457](https://www.rfc-editor.org/rfc/rfc9457) formatida,
`Content-Type: application/problem+json` bilan qaytadi:

```json
{
  "type": "/problems/invalid-request",
  "title": "So'rov noto'g'ri",
  "status": 400,
  "detail": "Indikator kodi noto'g'ri",
  "instance": "/api/v1/indicators/XX",
  "errors": [{ "field": "code", "detail": "masalan TI-001" }]
}
```

Har bir javobda `X-Request-ID` sarlavhasi bor — murojaat qilishda shu identifikatorni ko'rsating.

| `type` | Status | Ma'nosi |
|---|---|---|
| `/problems/invalid-request` | 400 | Parametr yoki so'rov tanasi noto'g'ri; tafsilot `errors` maydonida |
| `/problems/not-found` | 404 | Obyekt yoki manzil mavjud emas |
| `/problems/database-unavailable` | 503 | Ma'lumotlar bazasi javob bermayapti (`/readyz`) |
| `/problems/internal` | 500 | Kutilmagan xato; jurnalda `X-Request-ID` bo'yicha qidiriladi |
