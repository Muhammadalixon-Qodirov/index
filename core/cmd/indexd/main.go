// indexd — INDEX axborot tizimining asosiy xizmati.
//
//	indexd migrate          sxema migratsiyalarini qo'llash
//	indexd seed [-data DIR] boshlang'ich ma'lumot paketini yuklash
//	indexd serve            HTTP API ni ishga tushirish
//	indexd compute          hisob siklini bajarish
//	indexd use              saytda ko'rinadigan rasmiy versiyani tanlash
//	indexd verify           oraliq hisobotni bazasiz qayta hosil qilish
//	indexd version
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/ask"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/auth"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/calc"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/config"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/httpapi"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/ingest"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/legal"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/seed"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/sign"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/store"
	"github.com/Muhammadalixon-Qodirov/index/db"
)

// commands — bazaga ulanishni talab qilmaydigan buyruqlar.
var commands = map[string]func(args []string) error{}

// version build paytida -ldflags "-X main.version=..." bilan beriladi.
var version = "dev"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "indexd:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		usage()
		return errors.New("buyruq ko'rsatilmagan")
	}
	if fn, ok := commands[args[0]]; ok {
		return fn(args[1:])
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := newLogger(cfg.LogLevel)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch args[0] {
	case "version":
		fmt.Println(version)
		return nil
	case "migrate":
		return cmdMigrate(ctx, cfg, log)
	case "seed":
		fs := flag.NewFlagSet("seed", flag.ContinueOnError)
		dir := fs.String("data", cfg.DataDir, "ma'lumot paketi katalogi")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		return cmdSeed(ctx, cfg, log, *dir)
	case "compute":
		fs := flag.NewFlagSet("compute", flag.ContinueOnError)
		m := fs.String("methodology", "", "metodologiya versiyasi (standart — joriy)")
		c := fs.String("compass", "", "kompas versiyasi (standart — joriy)")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		return cmdCompute(ctx, cfg, log, *m, *c)
	case "user":
		return cmdUser(ctx, cfg, args[1:])
	case "publish":
		return cmdPublish(ctx, cfg, log, args[1:])
	case "use":
		fs := flag.NewFlagSet("use", flag.ContinueOnError)
		m := fs.String("methodology", "", "rasmiy natijasi e'lon qilingan versiya, masalan 1.3")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		return cmdUse(ctx, cfg, log, *m)
	case "siat":
		return cmdSIAT(ctx, cfg, log, args[1:])
	case "quality":
		return cmdQuality(ctx, cfg, log, args[1:])
	case "demo":
		return cmdDemo(ctx, cfg, log, args[1:])
	case "serve":
		fs := flag.NewFlagSet("serve", flag.ContinueOnError)
		migrate := fs.Bool("migrate", false, "ishga tushishdan oldin migratsiyalarni qo'llash")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *migrate {
			if err := cmdMigrate(ctx, cfg, log); err != nil {
				return err
			}
		}
		return cmdServe(ctx, cfg, log)
	default:
		usage()
		return fmt.Errorf("noma'lum buyruq %q", args[0])
	}
}

func cmdMigrate(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	pool, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	res, err := store.Migrate(ctx, pool, db.Migrations)
	if err != nil {
		return err
	}
	for _, name := range res.Applied {
		log.Info("migratsiya qo'llandi", "file", name)
	}
	log.Info("sxema dolzarb", "version", res.Current, "applied", len(res.Applied))
	return nil
}

func cmdSeed(ctx context.Context, cfg config.Config, log *slog.Logger, dir string) error {
	pool, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	start := time.Now()
	st, err := seed.Load(ctx, pool, dir)
	if err != nil {
		return err
	}
	log.Info("ma'lumot paketi yuklandi",
		"regions", st.Regions, "directions", st.Directions, "indicators", st.Indicators,
		"sources", st.Sources, "observations", st.Observations, "goalposts", st.Goalposts,
		"compass_cells", st.CompassCells, "siat_bindings", st.Bindings, "absolute", st.Absolute,
		"districts", st.Districts, "district_values", st.DistrictValues, "executors", st.Executors,
		"documents", st.Documents, "took", time.Since(start).Round(time.Millisecond))
	return nil
}

func cmdCompute(ctx context.Context, cfg config.Config, log *slog.Logger, methodology, compass string) error {
	pool, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	id, err := calc.NewRunner(pool, log).Run(ctx, calc.Request{Methodology: methodology, Compass: compass})
	if err != nil {
		return fmt.Errorf("sikl %d: %w", id, err)
	}
	var summary string
	if err := pool.QueryRow(ctx, `SELECT summary::text FROM calc.run WHERE id = $1`, id).Scan(&summary); err != nil {
		return err
	}
	fmt.Printf("sikl %d bajarildi: %s\n", id, summary)
	return nil
}

func cmdUse(ctx context.Context, cfg config.Config, log *slog.Logger, methodology string) error {
	pool, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := calc.UseMethodology(ctx, pool, methodology); err != nil {
		return err
	}
	log.Info("joriy metodologiya almashtirildi", "version", methodology)
	return nil
}

func cmdServe(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	pool, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	signer, err := sign.NewMock(ctx, pool)
	if err != nil {
		return fmt.Errorf("imzo provayderi: %w", err)
	}
	log.Warn("E-IMZO demo rejimida (eimzo-mock): imzolar faqat shu tizim ichida haqiqiy")
	ing := ingest.NewService(pool, log, ingest.NewSIAT(cfg.SIATBaseURL))
	if cfg.SIATSyncEvery > 0 {
		log.Info("SIAT avtomatik yuklash yoqilgan", "every", cfg.SIATSyncEvery)
		go ing.Schedule(ctx, cfg.SIATSyncEvery)
	}
	var mailer legal.Mailer
	if cfg.SMTPAddr != "" {
		mailer = legal.SMTP{Addr: cfg.SMTPAddr, From: cfg.SMTPFrom, User: cfg.SMTPUser, Password: cfg.SMTPPassword}
	}
	docs := legal.NewService(pool, log, legal.NewClient(cfg.LexBaseURL, time.Second), signer, mailer)
	if cfg.LexSyncEvery > 0 {
		log.Info("lex.uz avtomatik tekshiruvi yoqilgan", "every", cfg.LexSyncEvery)
	}
	go docs.Schedule(ctx, cfg.LexSyncEvery)
	var model *ask.Model
	if cfg.LLMURL != "" {
		log.Info("yordamchi til modeli bilan ishlaydi", "model", cfg.LLMModel)
		model = ask.NewModel(cfg.LLMURL, cfg.LLMModel, cfg.LLMKey, cfg.LLMTimeout)
	}
	runner := calc.NewRunner(pool, log)
	go runner.Work(ctx)
	api := httpapi.New(httpapi.Options{
		DB: pool, Logger: log, AllowedOrigins: cfg.AllowedOrigins, Version: version,
		Auth:                 auth.NewService(pool, cfg.SessionTTL),
		Signer:               signer,
		Runner:               runner,
		Ingest:               ing,
		Legal:                docs,
		Ask:                  ask.NewService(pool, log, model),
		AnonymousHourlyLimit: cfg.AnonymousHourlyLimit,
		CookieSecure:         cfg.CookieSecure,
		TrustProxy:           cfg.TrustProxy,
		SessionTTL:           cfg.SessionTTL,
		Background:           ctx,
	})
	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 16,
	}
	errc := make(chan error, 1)
	go func() {
		log.Info("HTTP tinglanmoqda", "addr", cfg.HTTPAddr, "version", version)
		errc <- srv.ListenAndServe()
	}()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Info("to'xtatilmoqda")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

func newLogger(level string) *slog.Logger {
	var lv slog.Level
	if err := lv.UnmarshalText([]byte(level)); err != nil {
		lv = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lv}))
}

func usage() {
	fmt.Fprint(os.Stderr, `foydalanish: indexd <buyruq> [parametrlar]

buyruqlar:
  migrate              sxema migratsiyalarini qo'llash
  seed [-data DIR]     boshlang'ich ma'lumot paketini yuklash
  serve [-migrate]     HTTP API ni ishga tushirish
  compute [-methodology V]  hisob siklini bajarish va natijani saqlash
  user add -login L -name N -role R [-region SOATO] [-org NOM -org-kind TUR]
                       foydalanuvchi yaratish (parol: INDEX_NEW_PASSWORD yoki stdin)
  publish -run ID -login L
                       siklni rasmiy e'lon qilish (imzo paroli: INDEX_SIGN_PASSWORD yoki stdin)
  siat check|sync [-indicators KODLAR] [-force]
                       SIAT to'plamlarini solishtirish yoki tasdiqlanganlarini yuklash
  quality scan         paneldagi barcha qiymatlarni validatsiya qoidalari bo'yicha tekshirish
  documents [-out DIR] RAQAM...
                       lex.uz hujjatlarini boshlang'ich paket ko'rinishida saqlash
  demo                 namoyish uchun har bir roldan foydalanuvchi, hisob va rasmiy natija
  verify [-data DIR] [-scope baseline|full]
                       oraliq hisobot natijalarini bazasiz qayta hosil qilish
  version              versiyani chiqarish

muhit o'zgaruvchilari: INDEX_DATABASE_URL, INDEX_HTTP_ADDR, INDEX_DATA_DIR,
  INDEX_ALLOWED_ORIGINS, INDEX_LOG_LEVEL, INDEX_SHUTDOWN_TIMEOUT_SEC,
  INDEX_LEX_BASE_URL, INDEX_LEX_SYNC_HOURS, INDEX_SMTP_ADDR, INDEX_SMTP_FROM,
  INDEX_LLM_URL, INDEX_LLM_MODEL
`)
}
