package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Muhammadalixon-Qodirov/index/core/internal/legal"
)

func init() { commands["documents"] = cmdDocuments }

// cmdDocuments lex.uz hujjatlarini boshlang'ich paket ko'rinishida (data/legal/documents) saqlaydi.
// Bazaga ulanmaydi; -html berilsa, tarmoq o'rniga avval saqlangan sahifalar o'qiladi.
func cmdDocuments(args []string) error {
	fs := flag.NewFlagSet("documents", flag.ContinueOnError)
	out := fs.String("out", "data/legal/documents", "natija katalogi")
	local := fs.String("html", "", "saqlangan sahifalar katalogi (<raqam>.html)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	client := legal.NewClient("https://lex.uz", time.Second)
	for i, arg := range fs.Args() {
		id, err := strconv.ParseInt(strings.TrimPrefix(arg, "-"), 10, 64)
		if err != nil {
			return fmt.Errorf("hujjat raqami %q noto'g'ri", arg)
		}
		var d *legal.Document
		if *local != "" {
			page, err := os.ReadFile(filepath.Join(*local, strconv.FormatInt(id, 10)+".html"))
			if err != nil {
				return err
			}
			d, err = legal.ParseDocument(-id, string(page))
			if err != nil {
				return fmt.Errorf("%d: %w", id, err)
			}
		} else {
			if i > 0 {
				time.Sleep(time.Second)
			}
			if d, err = client.Document(context.Background(), -id); err != nil {
				return fmt.Errorf("%d: %w", id, err)
			}
		}
		if len(d.Paragraphs) == 0 {
			fmt.Printf("%d\t%s\tmatn yo'q, saqlanmadi\n", id, d.Number)
			continue
		}
		raw, err := json.MarshalIndent(d, "", " ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(*out, strconv.FormatInt(id, 10)+".json"), append(raw, '\n'), 0o644); err != nil {
			return err
		}
		fmt.Printf("%d\t%s\t%s\t%d abzas\t%s\n", id, d.Number, d.Adopted, len(d.Paragraphs), d.Title)
	}
	return nil
}
