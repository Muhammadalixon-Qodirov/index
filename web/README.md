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
| `app/[lang]/cabinet/`, `app/[lang]/login/` | Yopiq qism: xodimlar kabineti va kirish |
| `components/` | Grafiklar (SVG), navigatsiya; `explorer.tsx` — interaktiv xarita, `atlas.tsx` — uning ma'lumoti; `district-explorer.tsx`, `district-map.tsx` — tumanlar xaritasi |
| `public/geo/districts.json` | 206 tuman chegarasi; `tools/build_district_geometry.py` yig'adi |
| `lib/i18n.ts`, `lib/content.ts` | Uch tildagi matnlar, atamalar, birliklar |
| `lib/api.ts` | Ochiq ma'lumot mijozi (faqat serverda, javob 5 daqiqa saqlanadi) |
| `lib/closed.ts`, `lib/send.ts` | Yopiq so'rovlar: serverda o'qish (keshsiz), brauzerdan yozish |
| `lib/cabinet-text.ts` | Kabinet matnlari uch tilda |
| `lib/scale.ts`, `lib/format.ts` | Rang pog'onalari, o'q belgilari, son yozuvi |

Qoidalar:

- Tanlangan yil (`?year=`) barcha bo'limlarda saqlanadi.
- Ball rangi hamma joyda bitta 7 pog'onali shkaladan olinadi va yonida son turadi.
- Har bir xarita va grafikning jadval ko'rinishi bor.
- To'ldirilgan qiymatlar `*` bilan belgilanadi, ma'lumot yo'q joy 0 deb ko'rsatilmaydi.

## Kabinet

`/uz/login` orqali ochiladi. Namoyish foydalanuvchilarini `make demo` yaratadi.

| Bo'lim | Kimga |
|---|---|
| Prognoz, xavf zonalari, strategik kompas, ssenariy, tuman yetishmovchiligi | tadqiqotchidan boshqa barcha rollar |
| Topshiriqlar: o'ziga tegishlisi, «tanishdim» belgisi | idora xodimi, hududiy nazoratchi |
| Qaror va topshiriqlar: tekshirish, yuborish, nazorat | operator, administrator |
| Ma'lumot sifati, hisob sikllari | operator, metodolog, administrator |
| Ma'lumot kiritish | operator |
| Chegara qiymatlari | metodolog (taklifni boshqa metodolog tasdiqlaydi) |
| Foydalanuvchilar, audit jurnali | administrator |
| Hisobim: parol, API kalitlari | hamma; kalitlar tadqiqotchiga |

Sahifa huquqqa qarab menyuni yashiradi, lekin himoya API da: u har bir so'rovda huquqni o'zi
tekshiradi. Yozish amallari faqat `INDEX_ALLOWED_ORIGINS` dagi manzildan qabul qilinadi, shuning
uchun sayt boshqa portda ochilsa, shu o'zgaruvchini ham o'zgartirish kerak.
