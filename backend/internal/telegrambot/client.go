package telegrambot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type telegramClient interface {
	GetUpdates(context.Context, int64) ([]Update, error)
	SendMessage(context.Context, int64, string) error
}

type apiClient struct {
	token      string
	httpClient *http.Client
}

type apiResponse struct {
	OK          bool            `json:"ok"`
	Description string          `json:"description"`
	Result      json.RawMessage `json:"result"`
}

type Update struct {
	ID      int64   `json:"update_id"`
	Message Message `json:"message"`
}

type Message struct {
	Chat struct {
		ID int64 `json:"id"`
	} `json:"chat"`
	Text string `json:"text"`
}

func newAPIClient(token string) telegramClient {
	return &apiClient{
		token:      token,
		httpClient: &http.Client{Timeout: 35 * time.Second},
	}
}

func (c *apiClient) GetUpdates(ctx context.Context, offset int64) ([]Update, error) {
	var updates []Update
	if err := c.call(ctx, "getUpdates", url.Values{
		"offset":  {strconv.FormatInt(offset, 10)},
		"timeout": {"25"},
	}, &updates); err != nil {
		return nil, err
	}
	return updates, nil
}

func (c *apiClient) SendMessage(ctx context.Context, chatID int64, text string) error {
	return c.call(ctx, "sendMessage", url.Values{
		"chat_id": {strconv.FormatInt(chatID, 10)},
		"text":    {text},
	}, nil)
}

func (c *apiClient) call(ctx context.Context, method string, params url.Values, result any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://api.telegram.org/bot"+c.token+"/"+method, bytes.NewBufferString(params.Encode()))
	if err != nil {
		return fmt.Errorf("create Telegram %s request: %s", method, strings.ReplaceAll(err.Error(), c.token, "[REDACTED]"))
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("call Telegram %s: %s", method, strings.ReplaceAll(err.Error(), c.token, "[REDACTED]"))
	}
	defer resp.Body.Close()

	var body apiResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&body); err != nil {
		return fmt.Errorf("decode Telegram %s response: %w", method, err)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices || !body.OK {
		description := strings.ReplaceAll(body.Description, c.token, "[REDACTED]")
		return fmt.Errorf("Telegram %s failed (HTTP %d): %s", method, resp.StatusCode, description)
	}
	if result != nil {
		if err := json.Unmarshal(body.Result, result); err != nil {
			return fmt.Errorf("decode Telegram %s result: %w", method, err)
		}
	}
	return nil
}
