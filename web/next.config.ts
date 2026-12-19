import type { NextConfig } from "next";

const api = process.env.INDEX_API_URL ?? "http://localhost:8080";

const config: NextConfig = {
  output: "standalone",
  poweredByHeader: false,
  // Brauzer API ga shu domen orqali murojaat qiladi: CORS va alohida cookie domeni kerak emas.
  rewrites: async () => [{ source: "/api/v1/:path*", destination: `${api}/api/v1/:path*` }],
  headers: async () => [{
    source: "/((?!api/).*)",
    headers: [
      { key: "X-Content-Type-Options", value: "nosniff" },
      { key: "X-Frame-Options", value: "DENY" },
      { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
      { key: "Content-Security-Policy", value:
        "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; object-src 'none'; base-uri 'self'; "
        + "form-action 'self'; frame-ancestors 'none'; "
        + `script-src 'self' 'unsafe-inline'${process.env.NODE_ENV === "development" ? " 'unsafe-eval'" : ""}` },
    ],
  }],
};

export default config;
