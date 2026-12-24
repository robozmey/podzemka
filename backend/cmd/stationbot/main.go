package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	"github.com/robozmey/podzemka/backend/internal/overpass"
	"github.com/robozmey/podzemka/backend/internal/repository"
	"github.com/robozmey/podzemka/backend/internal/stationwatch"
	"github.com/robozmey/podzemka/backend/internal/telegrambot"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	only := flag.String("only", "", "проверять только один город по точному названию или slug")
	once := flag.Bool("once", false, "выполнить проверку сейчас и завершить работу")
	flag.Parse()

	if err := godotenv.Load(); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("загрузить .env: %w", err)
	}
	token := os.Getenv("TELEGRAM_BOT_TOKEN")
	if token == "" {
		return errors.New("TELEGRAM_BOT_TOKEN is not set")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	openCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	db, err := repository.OpenPostgres(openCtx)
	cancel()
	if err != nil {
		return err
	}
	defer db.Close()

	store := repository.NewPostgresRepository(db)
	check := func(ctx context.Context, only string) (stationwatch.CheckReport, error) {
		return stationwatch.CheckOnce(ctx, store, overpass.FetchCityFresh, only)
	}
	bot := telegrambot.New(token, store, check)
	err = bot.Run(ctx, *only, *once)
	if errors.Is(err, context.Canceled) && ctx.Err() != nil {
		return nil
	}
	return err
}
