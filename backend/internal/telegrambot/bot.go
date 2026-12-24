package telegrambot

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"
	_ "time/tzdata"

	"github.com/robozmey/podzemka/backend/internal/stationwatch"
)

type subscriberStore interface {
	AddTelegramSubscriber(context.Context, int64) error
	RemoveTelegramSubscriber(context.Context, int64) error
	ListTelegramSubscribers(context.Context) ([]int64, error)
}

type checkFunc func(context.Context, string) (stationwatch.CheckReport, error)

type Bot struct {
	client  telegramClient
	store   subscriberStore
	check   checkFunc
	checkMu sync.Mutex
}

func New(token string, store subscriberStore, check checkFunc) *Bot {
	return &Bot{client: newAPIClient(token), store: store, check: check}
}

func (b *Bot) Run(ctx context.Context, only string, once bool) error {
	if once {
		return b.checkAndNotify(ctx, only, 0)
	}

	location, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		return fmt.Errorf("load Moscow timezone: %w", err)
	}
	go b.poll(ctx)
	for {
		delay := time.Until(nextRun(time.Now(), location))
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
			if err := b.checkAndNotify(ctx, only, 0); err != nil {
				log.Printf("Ежедневная проверка не выполнена: %v", err)
			}
		}
	}
}

func nextRun(now time.Time, location *time.Location) time.Time {
	localNow := now.In(location)
	next := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 3, 0, 0, 0, location)
	if !next.After(localNow) {
		next = next.AddDate(0, 0, 1)
	}
	return next
}

func (b *Bot) poll(ctx context.Context) {
	var offset int64
	for ctx.Err() == nil {
		updates, err := b.client.GetUpdates(ctx, offset)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("Ошибка получения обновлений Telegram: %v", err)
			if !wait(ctx, 5*time.Second) {
				return
			}
			continue
		}
		for _, update := range updates {
			if update.ID >= offset {
				offset = update.ID + 1
			}
			if err := b.handleMessage(ctx, update.Message); err != nil {
				log.Printf("Ошибка обработки команды Telegram: %v", err)
			}
		}
	}
}

func wait(ctx context.Context, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (b *Bot) handleMessage(ctx context.Context, message Message) error {
	text := strings.TrimSpace(message.Text)
	if message.Chat.ID == 0 || !strings.HasPrefix(text, "/") {
		return nil
	}
	fields := strings.Fields(text)
	command := strings.SplitN(fields[0], "@", 2)[0]
	args := strings.TrimSpace(strings.TrimPrefix(text, fields[0]))
	log.Printf("Команда Telegram от chat_id=%d: %s", message.Chat.ID, text)

	switch command {
	case "/start", "/help":
		return b.client.SendMessage(ctx, message.Chat.ID,
			"Бот ежедневно проверяет изменения станций метро в 03:00 МСК.\n"+
				"/subscribe — получать ежедневные уведомления\n"+
				"/unsubscribe — отключить уведомления\n"+
				"/check [город или slug] — выполнить разовую проверку")
	case "/subscribe":
		if err := b.store.AddTelegramSubscriber(ctx, message.Chat.ID); err != nil {
			return b.replyError(ctx, message.Chat.ID, "Не удалось оформить подписку.", err)
		}
		return b.client.SendMessage(ctx, message.Chat.ID, "Вы подписаны на уведомления о расхождениях.")
	case "/unsubscribe":
		if err := b.store.RemoveTelegramSubscriber(ctx, message.Chat.ID); err != nil {
			return b.replyError(ctx, message.Chat.ID, "Не удалось отменить подписку.", err)
		}
		return b.client.SendMessage(ctx, message.Chat.ID, "Подписка отменена.")
	case "/check":
		return b.checkAndNotify(ctx, args, message.Chat.ID)
	default:
		return b.client.SendMessage(ctx, message.Chat.ID, "Неизвестная команда. Отправьте /help для списка команд.")
	}
}

func (b *Bot) replyError(ctx context.Context, chatID int64, message string, cause error) error {
	return errors.Join(cause, b.client.SendMessage(ctx, chatID, message))
}

func (b *Bot) checkAndNotify(ctx context.Context, only string, requester int64) error {
	b.checkMu.Lock()
	defer b.checkMu.Unlock()

	checkCtx, cancel := context.WithTimeout(ctx, 20*time.Minute)
	defer cancel()
	report, checkErr := b.check(checkCtx, strings.Trim(strings.TrimSpace(only), `"'`))
	messages := formatReport(report)
	if checkErr != nil && requester != 0 {
		if err := b.client.SendMessage(ctx, requester, "Проверка завершилась с ошибкой: "+checkErr.Error()); err != nil {
			checkErr = errors.Join(checkErr, fmt.Errorf("send check error to requester: %w", err))
		}
	}
	if len(messages) == 0 && requester != 0 && checkErr == nil {
		if err := b.client.SendMessage(ctx, requester, "Проверка завершена: расхождений не найдено."); err != nil {
			return errors.Join(checkErr, err)
		}
	}
	if len(messages) > 0 {
		subscribers, err := b.store.ListTelegramSubscribers(ctx)
		if err != nil {
			return errors.Join(checkErr, fmt.Errorf("list Telegram subscribers: %w", err))
		}
		for _, text := range messages {
			for _, chatID := range subscribers {
				if chatID == requester {
					continue
				}
				if err := b.client.SendMessage(ctx, chatID, text); err != nil {
					log.Printf("Не удалось отправить уведомление в Telegram chat %d: %v", chatID, err)
				}
			}
			if requester != 0 {
				if err := b.client.SendMessage(ctx, requester, text); err != nil {
					return errors.Join(checkErr, fmt.Errorf("send check report to requester: %w", err))
				}
			}
		}
	}
	return checkErr
}

func formatReport(report stationwatch.CheckReport) []string {
	const maxMessageLength = 4000
	var messages []string
	for _, city := range report.Cities {
		if len(city.AppearedStations)+len(city.MissingStations) == 0 {
			continue
		}
		lines := []string{fmt.Sprintf("Расхождения в городе %s:", city.Name)}
		for _, name := range city.AppearedStations {
			lines = append(lines, "+ Появилась в OSM: "+name)
		}
		for _, name := range city.MissingStations {
			lines = append(lines, "- Не найдена в OSM: "+name)
		}
		message := strings.Join(lines, "\n")
		if len(message) <= maxMessageLength {
			messages = append(messages, message)
			continue
		}
		chunk := lines[0]
		for _, line := range lines[1:] {
			if len(chunk)+len(line)+1 > maxMessageLength {
				messages = append(messages, chunk)
				chunk = lines[0] + " (продолжение)"
			}
			chunk += "\n" + line
		}
		messages = append(messages, chunk)
	}
	return messages
}
