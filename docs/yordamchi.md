# Yordamchi

Yordamchi oddiy tilda berilgan savolga rasmiy natija va tekshirilgan hujjatlar asosida javob beradi.
Sahifa: `/uz/ask`, API: `POST /api/v1/ask`. O'zbek (lotin va kirill), rus va ingliz tillarini tushunadi.

## Qanday ishlaydi

1. **Savolni tushunish.** Savoldan mavzu, hudud, tuman, yo'nalish, ko'rsatkich va yil ajratiladi
   (`core/internal/ask/understand.go`, so'zlar ro'yxati `lexicon.go`).
2. **Ma'lumotni olish.** Qiymatlar bazadan o'qiladi: joriy metodologiyaning e'lon qilingan sikli,
   statistik ko'rsatkichlar, tumanlar bazasi, operator tekshirib yuborgan hujjatlar.
3. **Javob yozish.** Matn tayyor qoliplardan tuziladi. Javob ostida qaysi sikl, ko'rsatkich yoki
   hujjat bandi ishlatilgani ko'rsatiladi. Hujjat matni aynan keltiriladi.

Ma'lumot bo'lmasa, yordamchi buni ochiq aytadi va javobi bor savollarni taklif qiladi. Hududlarni
farqlamaydigan yo'nalish (masalan, 1.0 siklida «Uy-joy») bo'yicha o'rin aytilmaydi.

Prognoz va xavf zonalari faqat kabinetga kirgan va huquqi bor xodimga ko'rsatiladi.

## Til modeli

Til modeli ixtiyoriy va faqat birinchi qadamda, qoidalar savolni ishonchli tushunmaganida ishlatiladi.
U savolni tuzilgan so'rovga o'giradi. Tanlagan mavzu va kodlari reyestr bilan solishtiriladi,
noto'g'risi rad etiladi. Javob matni va raqamlarni model yozmaydi.

Model tizimning o'z serverida ishlashi kerak. OpenAI formatini qo'llaydigan har qanday server mos:
llama.cpp, vLLM, Ollama.

```sh
llama-server -m model.gguf --port 8081
INDEX_LLM_URL=http://127.0.0.1:8081/v1 INDEX_LLM_MODEL=model make run
```

Modelga savol matni va ochiq reyestr (hudud, yo'nalish, ko'rsatkich nomlari) beriladi. Model javob
bermasa yoki band bo'lsa, qoidalar natijasi ishlatiladi.

## Aniqlik

`core/internal/ask/testdata/questions.csv` da 97 ta savol bor: 57 tasi sozlash, 40 tasi sinov uchun.

| To'plam | Birinchi urinish | Hozir |
|---|---|---|
| Sinov (40) | 39 | 39 |
| Keyin tuzilgan og'zaki savollar (27) | 22 | xatolari tuzatilib, sozlash to'plamiga qo'shildi |

Savollarni qoidalarni yozgan muallif tuzgan. Haqiqiy foydalanuvchilar savollarida natija pastroq
bo'lishi mumkin.

## Cheklovlar

- Til modeli bilan ulanish soxta server yordamida sinalgan. Haqiqiy modelda aniqlik hali o'lchanmagan.
- Yordamchi ball tarkibini ko'rsatadi, lekin hayotdagi sababni isbotlamaydi.
- Savol matni jurnalga yozilmaydi. Uzunligi 500 belgigacha, mijoz uchun soatiga 600 ta savol.
