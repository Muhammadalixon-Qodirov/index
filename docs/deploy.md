# Serverga o'rnatish

Ubuntu 24.04, PostgreSQL 16+, Node.js 20+, Python 3.12, nginx, certbot. INDEX alohida `index`
foydalanuvchisi ostida ishlaydi va tashqariga faqat nginx orqali ochiladi.

| Qism | Joyi |
|---|---|
| Relizlar | `/opt/index/releases/<versiya>`, joriysi `/opt/index/current` |
| Sozlamalar | `/etc/index/index.env` (`deploy/index.env.example` asosida, 640 root:index) |
| API | `index-api.service`, 127.0.0.1:8180 |
| Sayt | `index-web.service`, 127.0.0.1:8181 |
| Tahlil | `index-analytics-watch.service`: hisob sikli tugashi bilan; `index-analytics.timer`: har kecha 03:20, tumanlar bilan birga |

## Birinchi o'rnatish

```sh
# o'z kompyuterida
deploy/release.sh /tmp/index.tar.gz

# serverda, root sifatida
useradd --system --home-dir /opt/index --shell /usr/sbin/nologin index
install -d /opt/index/releases && install -d -m 750 -g index /etc/index
sudo -u postgres createuser index --pwprompt
sudo -u postgres createdb -O index index
# /etc/index/index.env ni to'ldirish
```

Relizni ochib, `current` havolasini yo'naltirgach:

```sh
python3 -m venv /opt/index/venv
/opt/index/venv/bin/pip install "numpy>=2.2,<3" "scipy>=1.15,<2" "scikit-learn>=1.6,<2" "psycopg[binary]>=3.2,<4"
# index.env o'zgaruvchilari bilan, index foydalanuvchisi nomidan
bin/indexd migrate && bin/indexd seed && bin/indexd demo
cp deploy/*.service deploy/*.timer /etc/systemd/system/ && systemctl daemon-reload
systemctl enable --now index-api index-web index-analytics-watch index-analytics.timer
bin/indexd siat check              # 171 ta SIAT to'plamini solishtirish
# operator saytda dalillarni ko'rib tasdiqlaydi: Kabinet → Ma'lumot sifati
bin/indexd siat sync
bin/indexd compute -methodology 1.1 && bin/indexd compute -methodology 1.2   # tahlil o'zi boshlanadi
cp deploy/nginx.conf /etc/nginx/sites-available/index
ln -s /etc/nginx/sites-available/index /etc/nginx/sites-enabled/index
nginx -t && systemctl reload nginx
certbot --nginx -d index.xous.uz   # DNS yozuvi serverga qaragandan keyin
```

SIAT to'plamlari yuklanmaguncha 1.1 va 1.2 da daromad va kambag'allik yo'nalishlari bo'sh turadi.
1.0 (rasmiy natija) bunga bog'liq emas.

## Yangilash

Yangi relizni yoniga ochish, `bin/indexd migrate`, `current` ni almashtirish, so'ng
`systemctl restart index-api index-web index-analytics-watch`. Orqaga qaytish: `current` ni oldingi relizga qaytarish.
`web/.next` katalogi `index` foydalanuvchisiga tegishli bo'lishi kerak (sahifa keshi).
