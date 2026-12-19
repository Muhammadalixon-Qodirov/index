# INDEX — ishlab chiqish rejasi

Hududlarning ijtimoiy tabaqalashuvini monitoring qilish va strategik tartibga solish axborot tizimi.
Asos: «INDEX» texnik topshirig'i, oraliq hisobot (AL-9124104362) metodologiyasi, ma'lumot manbalari reyestri.

## 1. Arxitektura

```
                 ┌───────────────────────── web (Next.js, TypeScript) ─────────────────────────┐
                 │  ochiq qism · yopiq qism · ma'muriy qism · uz / ru / en                      │
                 └───────────────────────────────┬──────────────────────────────────────────────┘
                                                 │ REST /api/v1 (JSON, RFC 9457 xatolar)
┌────────────────────────────────── core (Go) ───┴──────────────────────────────────────────────┐
│ auth (JWT, 7 rol, OneID/E-IMZO adapterlari) · reyestrlar · ma'lumot kiritish va validatsiya   │
│ hisoblash yadrosi (10 bosqichli sikl) · natijalar API · eksport · GeoJSON · qarorlar moduli   │
│ audit jurnali · rate limit · rejalashtiruvchi (lex.uz, manbalarni tekshirish)                 │
└───────────────┬───────────────────────────────────────────────────────┬────────────────────────┘
                │ pgx                                                   │ psycopg (ml sxemasi)
        ┌───────┴────────┐                                  ┌───────────┴───────────────┐
        │ PostgreSQL 16+ │                                  │ analytics (Python)        │
        │ (+PostGIS ixt.)│                                  │ prognoz · anomaliya ·     │
        └────────────────┘                                  │ klasterlash · sezgirlik · │
                                                            │ xavf zonalari · tumanlar  │
                                                            └───────────────────────────┘
```

**Nega shunday bo'linadi**

- **Go (core)** — tez, bitta binar, past xotira; TT 4.1.4 dagi 1 000 bir vaqtdagi foydalanuvchi va
  soatiga 100 000 so'rov talabini qulay bajaradi. Hisoblash yadrosi ham Go'da: formulalar oddiy
  arifmetika, deterministik va tez (14 hudud siklining TT chegarasi 10 daqiqa, amalda < 1 s).
- **Python (analytics)** — statistik va ML kutubxonalar (numpy, scipy, scikit-learn) shu yerda.
  Har bir hisob siklidan keyin `make analyze` bilan ishga tushadi; ssenariy rejimi real vaqt talab
  qilgani uchun Go yadrosida bajariladi.
  Faqat o'qiydi: rasmiy hisob natijalarini o'zgartirmaydi, o'z natijasini alohida jadvallarga yozadi.
- **PostgreSQL** — Go bilan `pgx` orqali eng yaxshi ishlaydigan relyatsion baza; TT talabi
  (PostgreSQL 16 + PostGIS). Lokal ishlab chiqishda PostGIS ixtiyoriy, chegaralar JSONB da ham saqlanadi.

## 2. Repo tuzilishi

```
index/
├── core/                Go servis (cmd/indexd, internal/...)
├── analytics/           Python tahlil moduli (paketli ishga tushadi, alohida server emas)
├── web/                 Next.js ilova
├── db/migrations/       SQL migratsiyalar (core ichiga embed qilinadi)
├── data/                boshlang'ich ma'lumotlar (hududlar, yo'nalishlar, indikatorlar, panel,
│                        nazorat qiymatlari, chegaralar, NHH namunalari)
├── deploy/              docker-compose, nginx
└── docs/                reja, metodologiya, API, yo'riqnomalar
```

## 3. Ma'lumotlar bazasi (3NF)

| Sxema | Jadvallar |
|---|---|
| `ref` | region, district, district_metric, direction, indicator, data_source, methodology_version |
| `obs` | observation (xom qiymat + belgi: auto/manual/imputed), ingest_log, validation_issue |
| `cfg` | goalpost (+ taklif/tasdiq), dbni_base, cluster_coef, trend_coef, expert_mix, setting |
| `calc` | run, run_stage, indicator_score, direction_score, hithi, iti, convergence, strategy_mix |
| `ml` | job, forecast, backtest, anomaly, cluster_profile, sensitivity, risk_zone, district_gap, district_peer (analytics yozadi) |
| `legal` | executor, direction_keyword, document, paragraph, task, task_executor, task_region, receipt, notice |
| `iam` | org, app_user, api_key, session, login_attempt |
| `audit` | event (faqat INSERT; UPDATE/DELETE trigger bilan taqiqlangan), signature |

## 4. Hisoblash yadrosi (TT 4.3.1)

1. Validatsiyani tekshirish — ochiq `critical` muammo bo'lsa sikl boshlanmaydi.
2. Bo'shliqlarni to'ldirish — ichki bo'shliq chiziqli, chetdagi — eng yaqin qiymat; belgi bilan;
   to'ldirilgan ulush > 10% bo'lsa indikator hisobdan chiqadi.
3. Vinzorizatsiya — butun panel bo'yicha P5/P95 (chiziqli persentil).
4. Normallashtirish — P: (X−P5)/(P95−P5)·100, N: teskari, U: optimal oraliqdan chetlashish.
5. Yo'nalish bali — arifmetik o'rtacha.
6. HITHI — mavjud yo'nalishlar ballarining geometrik o'rtachasi, ε = 0,1.
7. Reyting, klaster (K1…K4), trend (T+/T−).
8. ITI — Gini, Theil L, CV (n−1), aholi vaznli Williamson; teskari goalpost shkala; o'rtacha.
9. Konvergensiya — σ (std, CV dinamikasi) va β (boshlang'ich daraja ~ o'sish regressiyasi), yo'nalishlar bo'yicha.
10. Strategik kompas — w = base · κ · τ / Z; natijani yozish, kirish xeshi (SHA-256).

**Tekshiruv:** oraliq hisobot nazorat qiymatlari (HITHI 2024, ITI 2010–2024, klaster chegaralari)
avtomatik test sifatida; bir xil kirish → bir xil natija testi.

## 5. Modullar va ekranlar

| # | Modul | Asosiy funksiyalar |
|---|---|---|
| 1 | Ma'lumot yig'ish | SIAT/hudud.stat.uz yuklovchi, qo'lda kiritish (hujjat rekvizitlari bilan), 12 validatsiya qoidasi, sifat paneli (CV < 2%, to'ldirilgan > 10%) |
| 2 | Hisoblash | 10 bosqichli sikl, jonli progress, rasmiy e'lon (E-IMZO), versiyalar |
| 3 | Vizualizatsiya | dashbord, xarita, matritsa, ITI, yo'nalishlar, indikatorlar, hudud sahifasi, solishtirish, qidiruv, metodologiya |
| 4 | Intellektual tahlil | anomaliya, prognoz (backtest + ishonch oralig'i), xavf zonalari, kompas, ssenariy, AI yordamchi |
| 5 | Qarorlar va topshiriqlar | lex.uz hujjatlari (regulation.gov.uz avtomatik o'qishni taqiqlagan, kelishuv kerak), topshiriq ajratish, filtrlash, qisqa mazmun, «tanishdim», nazorat jadvali, eslatmalar |
| 6 | Ochiq ma'lumot | ochiq API (kalit, limit), CSV/XLSX/JSON/PDF, GeoJSON, litsenziya va iqtibos |
| 7 | Ma'muriy | foydalanuvchilar, reyestrlar, chegara qiymatlari (2 kishi), strategik konfiguratsiya, sozlamalar |
| 8 | Xavfsizlik | 7 rol, server va interfeysda tekshiruv, parol siyosati, bloklash, audit, imzo |

## 6. Rollar (TT 2-jadval)

`anonymous`, `researcher`, `agency`, `regional`, `operator`, `methodologist`, `admin`.
Idoraviy foydalanuvchi va hududiy nazoratchiga tashkilot va hudud biriktiriladi.

## 7. Tashqi tizimlar (demo rejimi)

| Tizim | Demoda | Haqiqiy ulanish |
|---|---|---|
| SIAT / hudud.stat.uz | ochiq API, ishlaydi | — |
| lex.uz | oldindan yuklangan haqiqiy hujjatlar + kunlik tekshiruv | «Adolat» markazi bilan kelishuv |
| OneID | `oneid-mock` adapter (interfeys bir xil) | OAuth2 parametrlari .env da |
| E-IMZO | `eimzo-mock` imzo (PKCS#7 o'rniga HMAC) | E-IMZO API |
| Ijtimoiy reyestr, YMMT | belgilangan sinov to'plami | idoralararo integratsiya |

## 8. Bosqichlar

| Bosqich | Natija |
|---|---|
| 0 | Repo, reja, ma'lumot paketi (`data/`) |
| 1 | Baza sxemasi, migratsiyalar, Go skeleti, seed |
| 2 | Hisoblash yadrosi + nazorat testlari |
| 3 | Auth, rollar, audit, natijalar API, eksport, GeoJSON |
| 4 | Validatsiya, qo'lda kiritish, SIAT yuklovchi, sifat paneli |
| 5 | Analytics: prognoz, anomaliya, sezgirlik, klaster, xavf zonalari, ssenariy; tumanlarni solishtirish |
| 6 | Qarorlar va topshiriqlar moduli |
| 7 | Next.js: ochiq qism (dashbord, xarita, matritsa, ITI, hudud, solishtirish, metodologiya, manbalar) |
| 8 | Next.js: yopiq va ma'muriy qism (topshiriqlar, kompas, ssenariy, admin) |
| 9 | AI yordamchi, deploy, hujjatlar, yakuniy tekshiruv |
