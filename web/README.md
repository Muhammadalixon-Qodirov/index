# INDEX sayti

Next.js (App Router) va TypeScript. Sahifalar serverda tuziladi va Go API dan faqat rasmiy e'lon
qilingan natijalarni oladi. Brauzer API ga shu domen orqali murojaat qiladi.

```sh
make run          # API: http://localhost:8080
make web-setup    # paketlar (bir marta)
make web          # sayt: http://localhost:3000
make test-web     # testlar va tiplar
```

`INDEX_API_URL` — API manzili. U yig'ish paytida ham, ishga tushirishda ham kerak.

| Papka | Vazifasi |
|---|---|
| `app/[lang]/` | Sahifalar. Til manzilda: `/uz`, `/ru`, `/en` |
| `components/` | Grafiklar (SVG), xarita, navigatsiya |
| `lib/i18n.ts`, `lib/content.ts` | Uch tildagi matnlar, atamalar, birliklar |
| `lib/api.ts` | API mijozi (faqat serverda) |
| `lib/scale.ts`, `lib/format.ts` | Rang pog'onalari, o'q belgilari, son yozuvi |

Qoidalar:

- Tanlangan yil (`?year=`) barcha bo'limlarda saqlanadi.
- Ball rangi hamma joyda bitta 7 pog'onali shkaladan olinadi va yonida son turadi.
- Har bir xarita va grafikning jadval ko'rinishi bor.
- To'ldirilgan qiymatlar `*` bilan belgilanadi, ma'lumot yo'q joy 0 deb ko'rsatilmaydi.
