package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"strings"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/config"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/ingest"
	"github.com/Muhammadalixon-Qodirov/index/core/internal/store"
)

// cmdSIAT — siat check | siat sync. Bog'lanishni tasdiqlash ataylab CLI da yo'q: uni operator
// tizim interfeysida dalilni ko'rib, o'z nomidan bajaradi.
func cmdSIAT(ctx context.Context, cfg config.Config, log *slog.Logger, args []string) error {
	if len(args) == 0 || (args[0] != "check" && args[0] != "sync") {
		return errors.New("foydalanish: indexd siat check|sync [-indicators TI-001,TI-002] [-force]")
	}
	fs := flag.NewFlagSet("siat "+args[0], flag.ContinueOnError)
	list := fs.String("indicators", "", "indikator kodlari, vergul bilan (bo'sh — hammasi)")
	force := fs.Bool("force", false, "manba yangilanmagan bo'lsa ham qayta yuklash (sync)")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	var codes []string
	for _, c := range strings.Split(*list, ",") {
		if c = strings.TrimSpace(c); c != "" {
			codes = append(codes, c)
		}
	}
	pool, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	svc := ingest.NewService(pool, log, ingest.NewSIAT(cfg.SIATBaseURL))

	if args[0] == "sync" {
		sum, err := svc.Sync(ctx, ingest.SyncOptions{Indicators: codes, Force: *force}, nil)
		if err != nil {
			return err
		}
		fmt.Printf("tekshirildi %d, yangilanmagan %d, yuklandi %d, xato %d; yangi %d, o'zgargan %d, karantin %d, topilma %d\n",
			sum.Checked, sum.NotModified, sum.Loaded, sum.Failed,
			sum.Totals.Inserted, sum.Totals.Updated, sum.Totals.Quarantined, sum.Findings)
		for code, e := range sum.Errors {
			fmt.Printf("  %s: %s\n", code, e)
		}
		if sum.Aborted {
			return errors.New("manba javob bermagani uchun yuklash to'xtatildi")
		}
		return nil
	}

	if len(codes) == 0 {
		if err := pool.QueryRow(ctx, `SELECT coalesce(array_agg(indicator ORDER BY indicator), '{}') FROM ref.siat_binding`).
			Scan(&codes); err != nil {
			return err
		}
	}
	failed := 0
	for _, code := range codes {
		ev, err := svc.Propose(ctx, code, 0, nil)
		if err != nil {
			failed++
			fmt.Printf("%s  XATO: %v\n", code, err)
			continue
		}
		fmt.Printf("%s  to'plam %-5d mos %d/%d, yangi %d, o'rtacha farq %.1f%%  %s\n",
			code, ev.Dataset, ev.Same, ev.Compared, ev.New, ev.MeanShift*100, ev.Name)
	}
	if failed > 0 {
		return fmt.Errorf("%d ta to'plam tekshirilmadi", failed)
	}
	return nil
}

func cmdQuality(ctx context.Context, cfg config.Config, log *slog.Logger, args []string) error {
	if len(args) != 1 || args[0] != "scan" {
		return errors.New("foydalanish: indexd quality scan")
	}
	pool, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	res, err := ingest.NewService(pool, log, ingest.NewSIAT(cfg.SIATBaseURL)).Scan(ctx, nil)
	if err != nil {
		return err
	}
	fmt.Printf("%d indikator tekshirildi: %d topilma (%d yangi) %v\n", res.Indicators, res.Found, res.New, res.ByRule)
	return nil
}
