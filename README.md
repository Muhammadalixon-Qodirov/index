<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/rasmlar/logo-qorongi.svg">
  <img src="docs/rasmlar/logo.svg" alt="INDEX logotipi: 14 katak, 14 hudud" width="72">
</picture>

# INDEX

**Hududlarning ijtimoiy tabaqalashuvini monitoring qilish va strategik tartibga solish axborot tizimi.**

## 🌐 Jonli sayt: [index.xous.uz](https://index.xous.uz)

O'zbek, rus va ingliz tillarida, ro'yxatdan o'tish shart emas.
[Xarita](https://index.xous.uz/uz/map) ·
[Tumanlar](https://index.xous.uz/uz/districts) ·
[Solishtirish](https://index.xous.uz/uz/compare) ·
[Yordamchi](https://index.xous.uz/uz/ask) ·
[Metodologiya](https://index.xous.uz/uz/methodology)

[![Bosh sahifa](docs/rasmlar/bosh-sahifa.webp)](https://index.xous.uz)

INDEX O'zbekistonning 14 ta hududini yagona o'lchov bilan baholaydi, hududlar orasidagi farq
kengayayotgani yoki qisqarayotganini ko'rsatadi, har bir hudud uchun tartibga solish choralari
bo'yicha tavsiya beradi hamda hududga tegishli yangi qaror va topshiriqlarni mas'ul rahbarga
yetkazib, ular bilan tanishilganini nazorat qiladi.

| | |
|---|---|
| ![Hududlar xaritasi](docs/rasmlar/xarita.webp) Xarita: istalgan ko‘rsatkich, yil va hudud kartasi | ![Hudud sahifasi](docs/rasmlar/hudud-xorazm.webp) Hudud sahifasi |
| ![Tumanlar xaritasi](docs/rasmlar/tumanlar.webp) 206 tuman va shahar xaritasi: 15 ko‘rsatkich, 2010–2025 | ![Tengsizlik](docs/rasmlar/tengsizlik.webp) Hududlar orasidagi tengsizlik |
| ![Yordamchi](docs/rasmlar/yordamchi.webp) Savolga javob beruvchi yordamchi |

## Nimani aniqladik

- **Viloyat o'rtachasi muammoni yashiradi.** Qarshi shahrida 10 000 aholiga 99,5 shifokor, shu viloyatdagi
  Ko'kdala tumanida 5,6 (2025). O'xshash tumanlar darajasiga yetish uchun Ko'kdalaga taxminan 175 shifokor kerak
  (yuqori chegara: aholi qo'shni shaharda ham davolanadi).
- **Amaldagi reyting aholi soniga bog'liq** (Spearman 0,90): ko'p ko'rsatkich umumiy sonda. Aholi boshiga
  hisoblansa, Navoiy 13-o'rindan 2-o'ringa chiqadi, Samarqand 4-o'rindan 14-o'ringa tushadi. Tuzatilgan 1.2
  loyihasi tayyor, qaror metodologniki.

## Qanday tekshirdik

| Savol | Natija |
|---|---|
| Hisob to'g'rimi? | Metodologiya hisoboti qayta hosil qilindi: ITI farqi ko'pi bilan 0,066 ball (`make verify`) |
| Vaznlar o'zgarsa-chi? | Tasodifiy vaznlarda o'rinlar ko'pi bilan 1 taga siljiydi |
| Prognoz xatosi qancha? | 2021–2025-yillarda 1 yil oldinga o'rtacha 1,5 ball; "o'zgarmaydi" degan oddiy taxmin bilan teng |
| Xato ma'lumot topiladimi? | Ataylab kiritilgan 10 barobar xatoning 90 foizi topildi |

Batafsil: [tahlil modellari](docs/tahlil.md), [metodologiya](docs/metodologiya.md).

## Tuzilishi

| Qism | Texnologiya |
|---|---|
| `core/` | Go — API, hisoblash yadrosi, auth, audit, qarorlar moduli |
| `analytics/` | Python — prognoz, anomaliyalar, klasterlar izohi, sezgirlik, xavf zonalari, tumanlar |
| `web/` | Next.js + TypeScript — ochiq, yopiq va ma'muriy qism (uz / ru / en) |
| `deploy/` | systemd, nginx va reliz skripti |
| `db/` | PostgreSQL migratsiyalari |
| `data/` | Hududlar, yo'nalishlar, indikatorlar, panel ma'lumotlari, nazorat qiymatlari, lex.uz hujjatlari |

## Tez boshlash

Talablar: Go 1.25+, Python 3.12+, Node.js 20+, PostgreSQL 16+ (lokal klaster `make db-init` bilan yaratiladi).

```sh
make db-init     # .pgdata/ da PostgreSQL, port 5433
make migrate     # sxemani yaratish
make seed        # data/ paketini yuklash
make compute     # hisob sikli (joriy metodologiya) — natija bazaga yoziladi
make demo        # har bir roldan foydalanuvchi, 1.0–1.4 sikllari, 1.0 va 1.3 ning rasmiy e'loni
make run         # API: http://localhost:8080/api/v1/meta
make web-setup   # sayt paketlari (bir marta)
make web         # sayt: http://localhost:3000
make test        # unit va integratsion testlar
make analytics-setup   # Python muhiti (bir marta)
make analyze     # oxirgi sikllar va tumanlar tahlili
make test-analytics    # tahlil moduli testlari
make test-web    # sayt testlari
make verify      # oraliq hisobot natijalarini bazasiz qayta hosil qilish
```

Yordamchi: [`docs/yordamchi.md`](docs/yordamchi.md). Serverga o'rnatish: [`docs/deploy.md`](docs/deploy.md).
Hisoblash metodologiyasi va hisobot bilan solishtirish: [`docs/metodologiya.md`](docs/metodologiya.md).

## API

| Endpoint | Tavsif |
|---|---|
| `GET /api/v1/meta` | Xizmat holati, joriy metodologiya, ma'lumot hajmi |
| `GET /api/v1/regions`, `/regions/{soato}` | Hududlar reyestri |
| `GET /api/v1/directions` | 12 yo'nalish va ularning guruhlari |
| `GET /api/v1/indicators?direction=&status=` | Indikatorlar reyestri, qamrov statistikasi bilan |
| `GET /api/v1/indicators/{code}` | Indikator pasporti va manbasi |
| `GET /api/v1/indicators/{code}/observations?region=&from=&to=&scope=` | Xom qiymatlar |
| `GET /api/v1/methodology/versions` | Metodologiya versiyalari |
| `GET /api/v1/sources` | Ma'lumot manbalari |
| `GET /api/v1/geo/regions` | Hudud chegaralari (GeoJSON) |
| `GET /api/v1/results/overview` | Rasmiy natija: umumiy ko'rinish |
| `GET /api/v1/results/{hithi,directions,iti,convergence,strategy}` | HITHI, yo'nalishlar, ITI, konvergensiya, strategik kompas |
| `GET /api/v1/results/regions/{soato}`, `/results/indicators/{code}` | Hudud va indikator kesimi |
| `GET /api/v1/geo/hithi` | HITHI xaritasi (GeoJSON) |
| `GET /api/v1/export/{dataset}?format=csv\|json\|xlsx` | `hithi`, `directions`, `iti`, `indicator-scores`, `strategy`, `observations` |
| `POST /api/v1/ask` | Yordamchi: oddiy tildagi savolga rasmiy natija va hujjatlar asosida javob |
| `GET /api/v1/runs?methodology=&status=&limit=` | Hisob sikllari |
| `GET /api/v1/runs/{id}` | Sikl holati, 10 bosqich va ko'rsatkichlari |
| `POST /api/v1/runs` | Hisob siklini boshlash |
| `POST /api/v1/runs/{id}/publish`, `/withdraw`; `GET …/signature` | Imzo bilan rasmiy e'lon qilish, qaytarib olish, imzoni tekshirish |
| `POST /api/v1/auth/{login,logout,password}`, `GET /auth/me` | Sessiya |
| `/api/v1/me/api-keys` | Shaxsiy API kalitlari (`X-API-Key` sarlavhasi) |
| `/api/v1/admin/{users,orgs,audit}`, `/admin/audit/verify` | Foydalanuvchilar, tashkilotlar, audit zanjiri |
| `/api/v1/quality/{rules,summary,issues,scan}` | Validatsiya qoidalari, sifat paneli, muammolar |
| `/api/v1/ingest`, `/ingest/manual`, `/ingest/siat` | Yuklash jurnali, qo'lda kiritish, SIAT yuklovchisi |
| `GET /api/v1/analytics/{sensitivity,clusters}` | Sezgirlik tahlili, K1–K4 toifalari izohi (ochiq) |
| `GET /api/v1/analytics/{forecast,risk-zones,anomalies}` | Prognoz, xavf zonalari, anomaliyalar (yopiq qism) |
| `GET /api/v1/analytics/compass` | Strategik kompas koeffitsiyentlari: baza, κ, τ (yopiq qism) |
| `GET, POST /api/v1/goalposts`, `POST /goalposts/{id}/{approve,reject}` | P5/P95 chegarasini taklif qilish; qarorni boshqa metodolog qabul qiladi |
| `POST /api/v1/scenario?format=json\|csv\|xlsx` | «Agar shunday qilinsa»: koeffitsiyent va qiymatlarni o'zgartirib ko'rish |
| `GET /api/v1/districts`, `/districts/metrics`, `/districts/values?metric=`, `/districts/{code}`, `/districts/compare?codes=` | 206 tuman va shahar, 15 ko'rsatkich |
| `GET /api/v1/districts/gaps?metric=`, `/districts/{code}/gaps` | O'xshash tumanlarga nisbatan yetishmovchilik (yopiq qism) |
| `GET /api/v1/regions/{soato}/documents`, `/executors` | Hududga oid hujjatlar, ijrochilar reyestri (ochiq) |
| `GET /api/v1/assignments`, `/assignments/{id}`, `POST …/{open,ack}` | O'ziga tegishli topshiriqlar va «tanishdim» belgisi |
| `GET /api/v1/notices`, `POST /notices/read` | Xabarnomalar |
| `/api/v1/documents`, `/documents/{id}/{send,dismiss,reopen}`, `/documents/sync`, `PATCH /tasks/{id}` | Operator: tekshirish, yuborish, lex.uz dan yig'ish |

Tahlil modellari va ularning aniqligi: [`docs/tahlil.md`](docs/tahlil.md).

Qaror va topshiriqlar moduli: [`docs/qarorlar.md`](docs/qarorlar.md).

Sayt tuzilishi: [`web/README.md`](web/README.md).

Ma'lumot yig'ish va sifat nazorati: [`docs/malumot-sifati.md`](docs/malumot-sifati.md).

### Rollar

Ochiq ma'lumot hisobsiz ko'rinadi, lekin faqat rasmiy e'lon qilingan sikl natijalari. Vakolatlar
ajratilgan: administrator natijani e'lon qila olmaydi, metodolog foydalanuvchi yarata olmaydi.

| Rol | Asosiy huquqlar |
|---|---|
| anonim | E'lon qilingan natijalar, reyestrlar, eksport |
| `researcher` | + API kalitlari |
| `agency`, `regional` | + prognoz, xavf zonalari, ssenariy, tumanlar yetishmovchiligi; topshiriqlar bilan tanishish |
| `operator` | Hisob sikli, ma'lumot kiritish, topshiriqlarni boshqarish |
| `methodologist` | Hisob sikli, rasmiy e'lon, chegara qiymatlari |
| `admin` | Foydalanuvchilar, tashkilotlar, audit |

`make demo` parollarni bir marta ekranga chiqaradi (yoki `INDEX_DEMO_PASSWORD` dan oladi).
E-IMZO hozircha namoyish provayderi (`eimzo-mock`) bilan ishlaydi: bunday imzo yuridik kuchga ega emas.

Xatolar RFC 9457 formatida: [`docs/api/problems.md`](docs/api/problems.md).

Ishlab chiqish rejasi: [`docs/REJA.md`](docs/REJA.md) · Ma'lumot paketi: [`data/README.md`](data/README.md)
