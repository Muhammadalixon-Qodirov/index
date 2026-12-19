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
| `/problems/invalid-request` | 400, 422 | Parametr yoki so'rov tanasi noto'g'ri; tafsilot `errors` maydonida |
| `/problems/unauthenticated` | 401 | Sessiya yoki API kaliti yo'q, muddati o'tgan yoki bekor qilingan |
| `/problems/invalid-credentials` | 401, 422 | Login yoki parol noto'g'ri; 422 — joriy parol yoki imzoni tasdiqlash paroli mos kelmadi |
| `/problems/forbidden` | 403 | Rolda bu amal uchun huquq yo'q |
| `/problems/csrf` | 403 | Cookie bilan kelgan o'zgartiruvchi so'rov ruxsat etilmagan manbadan |
| `/problems/not-found` | 404 | Obyekt yoki manzil mavjud emas |
| `/problems/results-not-published` | 404 | Rasmiy e'lon qilingan natija hali yo'q |
| `/problems/analysis-not-ready` | 404 | Bu sikl uchun tahlil (`make analyze`) hali bajarilmagan |
| `/problems/conflict` | 409 | Bunday obyekt allaqachon mavjud yoki uning joriy holatida bu amal mumkin emas |
| `/problems/self-modification` | 409 | Administrator o'z roli yoki holatini o'zgartira olmaydi |
| `/problems/wrong-status` | 409 | Siklning joriy holatida bu amal mumkin emas |
| `/problems/unsupported-media-type` | 415 | So'rov tanasi `application/json` bo'lishi kerak |
| `/problems/invalid-run` | 422 | Hisob siklini ishga tushirish parametrlari yaroqsiz |
| `/problems/invalid-scenario` | 422 | Ssenariy parametrlari yaroqsiz; sababi `detail` da |
| `/problems/invalid-user` | 422 | Foydalanuvchi ma'lumotlari yaroqsiz |
| `/problems/invalid-data` | 422 | Kiritilgan ma'lumot yoki muammoni yopish so'rovi yaroqsiz |
| `/problems/invalid-org` | 422 | Tashkilot ma'lumotlari yaroqsiz |
| `/problems/weak-password` | 422 | Parol talablarga mos emas |
| `/problems/signature-rejected` | 422 | Elektron imzo qabul qilinmadi |
| `/problems/account-locked` | 423 | Ketma-ket noto'g'ri urinishlar sabab hisob vaqtincha bloklangan |
| `/problems/rate-limited` | 429 | So'rovlar chegarasi oshdi; `Retry-After` ga qarang |
| `/problems/source-unavailable` | 502 | Tashqi manba (SIAT) javob bermadi yoki javob tuzilishi o'zgargan |
| `/problems/database-unavailable` | 503 | Ma'lumotlar bazasi javob bermayapti (`/readyz`) |
| `/problems/internal` | 500 | Kutilmagan xato; jurnalda `X-Request-ID` bo'yicha qidiriladi |
