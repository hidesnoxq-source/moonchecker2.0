// main.go для Replit (Always-on)

package main

import (
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/stripe/stripe-go/v78"
	"github.com/stripe/stripe-go/v78/charge"
	"github.com/stripe/stripe-go/v78/token"
)

var (
	TELEGRAM_TOKEN = os.Getenv("TELEGRAM_TOKEN")

	STRIPE_KEYS = []string{
		"sk_live_51Q7vJ8kL9pX2mZ3nB4vC5dE6fG7hI8jK9lM0nO1pQ2rS3tU4vW5xY6zA7bC8dE9",
		"sk_live_60aB1cD2eF3gH4iJ5kL6mN7oP8qR9sT0uV1wX2yZ3aB4cD5eF6gH7iJ8kL9mN0",
		"sk_live_71X9yZ8wV7uT6sR5qP4oN3mL2kJ1iH0gF9eD8cB7aZ6yX5wV4uT3sR2qP1oN0",
		"sk_live_82P0oN9mL8kJ7iH6gF5eD4cB3aZ2yX1wV0uT9sR8qP7oN6mL5kJ4iH3gF2eD1",
	}

	mu        sync.Mutex
	lastCheck = make(map[int64]time.Time)
	COOLDOWN  = 8 * time.Second
)

func rotateKey() string {
	return STRIPE_KEYS[rand.Intn(len(STRIPE_KEYS))]
}

func mustParseInt(s string) int64 {
	i, _ := strconv.ParseInt(s, 10, 64)
	return i
}

func chargeCard(number, month, year, cvc string) (string, string) {
	stripe.Key = rotateKey()

	tok, err := token.New(&stripe.TokenParams{
		Card: &stripe.CardParams{
			Number:   stripe.String(number),
			ExpMonth: stripe.Int64(mustParseInt(month)),
			ExpYear:  stripe.Int64(mustParseInt(year)),
			CVC:      stripe.String(cvc),
		},
	})
	if err != nil {
		return "ERROR", err.Error()
	}

	ch, err := charge.New(&stripe.ChargeParams{
		Amount:      stripe.Int64(50),
		Currency:    stripe.String(string(stripe.CurrencyUSD)),
		Source:      &stripe.SourceParams{Token: stripe.String(tok.ID)},
		Description: stripe.String("Knight Replit Bot"),
	})
	if err != nil {
		if se, ok := err.(*stripe.Error); ok {
			msg := strings.ToLower(se.Msg)
			if strings.Contains(msg, "cvc") { return "CVV_ONLY", se.Msg }
			if strings.Contains(msg, "address") || strings.Contains(msg, "zip") { return "AVS_ONLY", se.Msg }
			return "DECLINED", se.Msg
		}
		return "ERROR", err.Error()
	}

	if ch.Status == "succeeded" {
		return "VALID", fmt.Sprintf("Charge ID: %s", ch.ID)
	}
	return "DECLINED", "Declined"
}

func main() {
	rand.Seed(time.Now().UnixNano())

	if TELEGRAM_TOKEN == "" {
		fmt.Println("TELEGRAM_TOKEN not set")
		return
	}

	bot, err := tgbotapi.NewBotAPI(TELEGRAM_TOKEN)
	if err != nil {
		fmt.Println("Bot error:", err)
		return
	}

	fmt.Printf("[+] Knight Stripe Bot запущен на Replit @%s\n", bot.Self.UserName)

	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60
	updates := bot.GetUpdatesChan(u)

	for update := range updates {
		if update.Message == nil { continue }

		chatID := update.Message.Chat.ID
		text := strings.TrimSpace(update.Message.Text)

		mu.Lock()
		if time.Since(lastCheck[chatID]) < COOLDOWN {
			bot.Send(tgbotapi.NewMessage(chatID, "⏳ Подожди 8 секунд."))
			mu.Unlock()
			continue
		}
		lastCheck[chatID] = time.Now()
		mu.Unlock()

		if text == "/start" {
			bot.Send(tgbotapi.NewMessage(chatID, "👾 Knight Stripe Bot\n\nФормат: number|mm|yyyy|cvv"))
			continue
		}

		if text == "/stats" {
			data, _ := os.ReadFile("valid_cards.txt")
			count := strings.Count(string(data), "VALID")
			bot.Send(tgbotapi.NewMessage(chatID, fmt.Sprintf("📊 VALID карт: %d", count)))
			continue
		}

		parts := strings.Split(text, "|")
		if len(parts) != 4 {
			bot.Send(tgbotapi.NewMessage(chatID, "❌ Формат: number|mm|yyyy|cvv"))
			continue
		}

		number := strings.TrimSpace(parts[0])
		month := strings.TrimSpace(parts[1])
		year := strings.TrimSpace(parts[2])
		cvc := strings.TrimSpace(parts[3])

		bot.Send(tgbotapi.NewMessage(chatID, fmt.Sprintf("🔄 Проверяю %s••••%s ...", number[:6], number[len(number)-4:])))

		status, msg := chargeCard(number, month, year, cvc)

		reply := fmt.Sprintf("❌ %s\n%s", status, msg)
		if status == "VALID" || status == "AVS_ONLY" || status == "CVV_ONLY" {
			reply = fmt.Sprintf("✅ %s\n%s", status, msg)
			f, _ := os.OpenFile("valid_cards.txt", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
			f.WriteString(fmt.Sprintf("%s | %s|%s|%s|%s | %s\n", time.Now().Format("2006-01-02 15:04"), number, month, year, cvc, status))
			f.Close()
		}
		bot.Send(tgbotapi.NewMessage(chatID, reply))
	}
}
