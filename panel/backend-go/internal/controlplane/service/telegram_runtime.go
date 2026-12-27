package service

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/authz"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type telegramUser struct {
	ID        int64  `json:"id"`
	IsBot     bool   `json:"is_bot"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Username  string `json:"username"`
}

func (u telegramUser) DisplayName() string {
	name := strings.TrimSpace(u.FirstName + " " + u.LastName)
	if name != "" {
		return name
	}
	if u.Username != "" {
		return "@" + u.Username
	}
	return strconv.FormatInt(u.ID, 10)
}

type telegramChat struct {
	ID        int64  `json:"id"`
	Type      string `json:"type"`
	Title     string `json:"title"`
	Username  string `json:"username"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
}

func (c telegramChat) DisplayTitle() string {
	if t := strings.TrimSpace(c.Title); t != "" {
		return t
	}
	name := strings.TrimSpace(c.FirstName + " " + c.LastName)
	if name != "" {
		return name
	}
	if c.Username != "" {
		return "@" + c.Username
	}
	return strconv.FormatInt(c.ID, 10)
}

type telegramMessage struct {
	ThreadID       int64         `json:"message_thread_id,omitempty"`
	IsTopicMessage bool          `json:"is_topic_message,omitempty"`
	SenderChat     *telegramChat `json:"sender_chat,omitempty"`
	MessageID      int64         `json:"message_id"`
	From           *telegramUser `json:"from,omitempty"`
	Chat           telegramChat  `json:"chat"`
	Date           int64         `json:"date"`
	Text           string        `json:"text"`
}

type telegramCallbackQuery struct {
	ID      string           `json:"id"`
	From    telegramUser     `json:"from"`
	Message *telegramMessage `json:"message,omitempty"`
	Data    string           `json:"data"`
}

type telegramUpdate struct {
	UpdateID      int64                  `json:"update_id"`
	Message       *telegramMessage       `json:"message,omitempty"`
	CallbackQuery *telegramCallbackQuery `json:"callback_query,omitempty"`
}

type telegramBotCommand struct {
	Command     string `json:"command"`
	Description string `json:"description"`
}

type telegramAPIResponse struct {
	OK          bool            `json:"ok"`
	Result      json.RawMessage `json:"result,omitempty"`
	ErrorCode   int             `json:"error_code,omitempty"`
	Description string          `json:"description,omitempty"`
	Parameters  *struct {
		RetryAfter int `json:"retry_after,omitempty"`
	} `json:"parameters,omitempty"`
}

type telegramAPIError struct {
	HTTPStatus  int
	ErrorCode   int
	Description string
	RetryAfter  int
}

func (e *telegramAPIError) Error() string {
	code := e.ErrorCode
	if code == 0 {
		code = e.HTTPStatus
	}
	if strings.TrimSpace(e.Description) != "" {
		return fmt.Sprintf("telegram API error %d: %s", code, strings.TrimSpace(e.Description))
	}
	return fmt.Sprintf("telegram API error %d", code)
}

func classifyTelegramError(err error) (errorCode string, hint string) {
	if err == nil {
		return "", ""
	}
	var apiErr *telegramAPIError
	if errors.As(err, &apiErr) {
		code := apiErr.ErrorCode
		if code == 0 {
			code = apiErr.HTTPStatus
		}
		switch code {
		case http.StatusConflict:
			return "conflict_409", "检测到同一 Bot Token 正在其他实例轮询或仍启用了 Webhook。请确认未重复运行同 Token 实例，或点击「同步命令菜单」清理远端冲突后重试。"
		case http.StatusUnauthorized:
			return "auth_error", "Bot Token 无效或已被 BotFather 吊销，请重新核对并更新 Token。"
		case http.StatusTooManyRequests:
			return "rate_limited", "触发 Telegram 接口速率限制，系统已自动按退避策略降速重试。"
		case http.StatusForbidden:
			return "auth_error", "Bot 权限不足或被目标会话屏蔽，请检查会话状态。"
		}
	}
	if errors.Is(err, ErrTelegramVaultUnavailable) {
		return "vault_error", "Secret Vault 不可用，无法解密托管凭据。"
	}
	return "network_error", "无法连接 Telegram API，请检查网络连通性、自定义 API Base 地址或出站代理配置。"
}

// Start restores all enabled Telegram Bots from persistent storage. Safe to
// call multiple times; never blocks control-plane startup on Telegram network I/O.
func (s *TelegramBotService) Start() {
	if s == nil || s.store == nil {
		return
	}
	s.mu.Lock()
	if s.started || s.closed {
		s.mu.Unlock()
		return
	}
	s.started = true
	rootCtx := s.rootCtx
	s.mu.Unlock()

	rows, err := s.store.ListTelegramBots(rootCtx)
	if err != nil {
		s.logger.Printf("[telegram] failed to load bots on startup: %v", err)
		return
	}
	for _, row := range rows {
		if !row.Enabled {
			s.setRuntimeStopped(row.ID)
			continue
		}
		sec, secErr := s.resolveBotSecrets(rootCtx, row.SecretRef)
		if secErr != nil {
			code, hint := classifyTelegramError(secErr)
			s.setRuntimeError(row.ID, code, redactTelegramString(secErr.Error(), nil), hint)
			continue
		}
		if row.Mode == TelegramModeWebhook {
			s.setRuntimeWebhookReady(row.ID, s.botWebhookURL(row))
			rowCopy := row
			secCopy := cloneStringMap(sec)
			if !s.spawnBackground(func() {
				defer clearStringMap(secCopy)
				syncCtx, cancel := context.WithTimeout(rootCtx, s.requestTimeout)
				defer cancel()
				_ = s.callSetMyCommands(syncCtx, rowCopy.APIBaseURL, secCopy["bot_token"], secCopy["proxy_url"])
				if err := s.callSetWebhook(syncCtx, rowCopy.APIBaseURL, secCopy["bot_token"], secCopy["proxy_url"], s.botWebhookURL(rowCopy), secCopy["webhook_secret"]); err != nil && rootCtx.Err() == nil {
					code, hint := classifyTelegramError(err)
					s.setRuntimeError(rowCopy.ID, code, redactTelegramString(err.Error(), secCopy), hint)
				}
			}) {
				clearStringMap(secCopy)
			}
		} else {
			s.startPollingWorker(row, sec)
		}
		clearStringMap(sec)
	}
}

// Close gracefully cancels all polling workers and in-flight async diagnostics
// and waits until every goroutine has exited.
func (s *TelegramBotService) Close() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	s.rootCancel()
	for _, h := range s.workers {
		h.cancel()
	}
	s.workers = make(map[string]*botWorkerHandle)
	s.mu.Unlock()

	s.wg.Wait()
	return nil
}

func (s *TelegramBotService) reconcileBotRuntime(ctx context.Context, row storage.TelegramBotRow, prevMode string, resolvedSecrets map[string]string) {
	s.stopBotWorker(row.ID)

	botToken := strings.TrimSpace(resolvedSecrets["bot_token"])
	proxyURL := strings.TrimSpace(resolvedSecrets["proxy_url"])
	webhookSecret := strings.TrimSpace(resolvedSecrets["webhook_secret"])

	// When leaving webhook mode or disabling a webhook bot, best-effort deleteWebhook.
	if prevMode == TelegramModeWebhook && (!row.Enabled || row.Mode != TelegramModeWebhook) && botToken != "" {
		delCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		_ = s.callDeleteWebhook(delCtx, row.APIBaseURL, botToken, proxyURL)
		cancel()
	}

	if !row.Enabled {
		s.setRuntimeStopped(row.ID)
		return
	}

	if row.Mode == TelegramModeWebhook {
		webhookURL := s.botWebhookURL(row)
		setCtx, cancel := context.WithTimeout(ctx, s.requestTimeout)
		defer cancel()
		if err := s.callSetWebhook(setCtx, row.APIBaseURL, botToken, proxyURL, webhookURL, webhookSecret); err != nil {
			code, hint := classifyTelegramError(err)
			s.setRuntimeError(row.ID, code, redactTelegramString(err.Error(), resolvedSecrets), hint)
		} else {
			s.setRuntimeWebhookReady(row.ID, webhookURL)
			_ = s.callSetMyCommands(setCtx, row.APIBaseURL, botToken, proxyURL)
		}
		return
	}

	// Polling mode: if switching from webhook, ensure webhook is removed before starting worker.
	s.startPollingWorker(row, resolvedSecrets)
}

func (s *TelegramBotService) stopBotWorker(botID string) {
	s.mu.Lock()
	handle, ok := s.workers[botID]
	if ok {
		delete(s.workers, botID)
	}
	s.mu.Unlock()
	if ok && handle != nil {
		handle.cancel()
		<-handle.done
	}
}

func (s *TelegramBotService) spawnBackground(fn func()) bool {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return false
	}
	s.wg.Add(1)
	s.mu.Unlock()
	go func() {
		defer s.wg.Done()
		fn()
	}()
	return true
}

func (s *TelegramBotService) startPollingWorker(row storage.TelegramBotRow, resolvedSecrets map[string]string) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	if prev, ok := s.workers[row.ID]; ok {
		delete(s.workers, row.ID)
		s.mu.Unlock()
		prev.cancel()
		<-prev.done
		s.mu.Lock()
		if s.closed {
			s.mu.Unlock()
			return
		}
	}
	workerCtx, cancel := context.WithCancel(s.rootCtx)
	done := make(chan struct{})
	s.workers[row.ID] = &botWorkerHandle{cancel: cancel, done: done}
	s.runtimeStatus[row.ID] = TelegramBotRuntimeStatus{
		State: "running",
	}
	s.wg.Add(1)
	s.mu.Unlock()

	secCopy := cloneStringMap(resolvedSecrets)
	go func() {
		defer s.wg.Done()
		defer close(done)
		defer clearStringMap(secCopy)
		s.runPollingLoop(workerCtx, row, secCopy)
	}()
}

func (s *TelegramBotService) runPollingLoop(ctx context.Context, row storage.TelegramBotRow, sec map[string]string) {
	botToken := strings.TrimSpace(sec["bot_token"])
	proxyURL := strings.TrimSpace(sec["proxy_url"])
	offset := row.LastOffset
	backoff := s.pollBackoffMin

	// Best-effort startup command menu registration (never blocks polling on failure).
	initCtx, initCancel := context.WithTimeout(ctx, s.requestTimeout)
	_ = s.callSetMyCommands(initCtx, row.APIBaseURL, botToken, proxyURL)
	initCancel()

	for {
		if ctx.Err() != nil {
			return
		}
		pollTimeout := time.Duration(s.pollTimeoutSec)*time.Second + s.requestTimeout
		callCtx, cancel := context.WithTimeout(ctx, pollTimeout)
		updates, err := s.callGetUpdates(callCtx, row.APIBaseURL, botToken, proxyURL, offset, s.pollTimeoutSec)
		cancel()

		if ctx.Err() != nil {
			return
		}

		if err != nil {
			errCode, hint := classifyTelegramError(err)
			redactedErr := redactTelegramString(err.Error(), sec)
			wait := backoff
			var apiErr *telegramAPIError
			if errors.As(err, &apiErr) {
				if apiErr.ErrorCode == http.StatusConflict || apiErr.HTTPStatus == http.StatusConflict {
					wait = s.pollConflictBackoff
					s.setRuntimeError(row.ID, "conflict_409", redactedErr, hint)
				} else if apiErr.ErrorCode == http.StatusTooManyRequests || apiErr.HTTPStatus == http.StatusTooManyRequests {
					if apiErr.RetryAfter > 0 {
						wait = time.Duration(apiErr.RetryAfter) * time.Second
					}
					s.setRuntimeReconnecting(row.ID, errCode, redactedErr, hint)
				} else if apiErr.ErrorCode == http.StatusUnauthorized || apiErr.HTTPStatus == http.StatusUnauthorized {
					s.setRuntimeError(row.ID, "auth_error", redactedErr, hint)
				} else {
					s.setRuntimeReconnecting(row.ID, errCode, redactedErr, hint)
				}
			} else {
				s.setRuntimeReconnecting(row.ID, errCode, redactedErr, hint)
			}

			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			backoff *= 2
			if backoff > s.pollBackoffMax {
				backoff = s.pollBackoffMax
			}
			continue
		}

		// Poll succeeded: reset backoff and mark running.
		backoff = s.pollBackoffMin
		s.setRuntimeRunning(row.ID)

		var maxUpdateID int64
		for _, upd := range updates {
			if upd.UpdateID > maxUpdateID {
				maxUpdateID = upd.UpdateID
			}
			s.processUpdate(ctx, row, sec, upd)
		}
		if maxUpdateID > 0 && maxUpdateID+1 > offset {
			offset = maxUpdateID + 1
			_ = s.store.UpdateTelegramBotOffset(ctx, row.ID, offset)
		}
	}
}

// HandleWebhook validates the constant-time X-Telegram-Bot-Api-Secret-Token
// header and dispatches an incoming Telegram webhook update for botID.
func (s *TelegramBotService) HandleWebhook(ctx context.Context, botID, secretTokenHeader string, rawBody []byte) error {
	row, found, err := s.store.GetTelegramBot(ctx, botID)
	if err != nil {
		return err
	}
	if !found {
		return ErrTelegramBotNotFound
	}
	if !row.Enabled || row.Mode != TelegramModeWebhook {
		return ErrTelegramWebhookNotActive
	}
	sec, err := s.resolveBotSecrets(ctx, row.SecretRef)
	if err != nil {
		return err
	}
	defer clearStringMap(sec)

	expected := strings.TrimSpace(sec["webhook_secret"])
	presented := strings.TrimSpace(secretTokenHeader)
	if expected == "" || len(expected) != len(presented) || subtle.ConstantTimeCompare([]byte(expected), []byte(presented)) != 1 {
		s.auditTelegram(ctx, authz.Actor{ID: "telegram:webhook", Username: "webhook"}, "telegram.bot.webhook_rejected", row.ID, "denied", "invalid_secret_token", map[string]any{
			"reason": "missing or invalid X-Telegram-Bot-Api-Secret-Token",
		})
		return ErrTelegramWebhookUnauthorized
	}

	var upd telegramUpdate
	if err := json.Unmarshal(rawBody, &upd); err != nil {
		return fmt.Errorf("%w: invalid telegram update payload", ErrInvalidArgument)
	}
	s.touchRuntimeActivity(row.ID)
	s.processUpdate(ctx, row, sec, upd)
	return nil
}

// --- Runtime Status Helpers ---

func (s *TelegramBotService) setRuntimeStopped(botID string) {
	s.mu.Lock()
	s.runtimeStatus[botID] = TelegramBotRuntimeStatus{State: "stopped"}
	s.mu.Unlock()
}

func (s *TelegramBotService) setRuntimeRunning(botID string) {
	now := s.now().UTC().Format(time.RFC3339)
	s.mu.Lock()
	prev := s.runtimeStatus[botID]
	prev.State = "running"
	prev.ErrorCode = ""
	prev.LastError = ""
	prev.DiagnosticHint = ""
	prev.LastPollAt = now
	s.runtimeStatus[botID] = prev
	s.mu.Unlock()
}

func (s *TelegramBotService) setRuntimeWebhookReady(botID, webhookURL string) {
	s.mu.Lock()
	prev := s.runtimeStatus[botID]
	prev.State = "webhook_ready"
	prev.ErrorCode = ""
	prev.LastError = ""
	prev.DiagnosticHint = ""
	prev.WebhookActive = true
	prev.WebhookURL = webhookURL
	s.runtimeStatus[botID] = prev
	s.mu.Unlock()
}

func (s *TelegramBotService) setRuntimeReconnecting(botID, errCode, errMsg, hint string) {
	now := s.now().UTC().Format(time.RFC3339)
	s.mu.Lock()
	prev := s.runtimeStatus[botID]
	prev.State = "reconnecting"
	prev.ErrorCode = errCode
	prev.LastError = truncateRunes(errMsg, 400)
	prev.DiagnosticHint = hint
	prev.LastErrorAt = now
	s.runtimeStatus[botID] = prev
	s.mu.Unlock()
}

func (s *TelegramBotService) setRuntimeError(botID, errCode, errMsg, hint string) {
	now := s.now().UTC().Format(time.RFC3339)
	s.mu.Lock()
	prev := s.runtimeStatus[botID]
	prev.State = "error"
	prev.ErrorCode = errCode
	prev.LastError = truncateRunes(errMsg, 400)
	prev.DiagnosticHint = hint
	prev.LastErrorAt = now
	s.runtimeStatus[botID] = prev
	s.mu.Unlock()
}

func (s *TelegramBotService) touchRuntimeActivity(botID string) {
	now := s.now().UTC().Format(time.RFC3339)
	s.mu.Lock()
	prev := s.runtimeStatus[botID]
	prev.LastActivityAt = now
	s.runtimeStatus[botID] = prev
	s.mu.Unlock()
}

// --- Telegram Bot API HTTP Client Methods ---

func (s *TelegramBotService) httpClientForBot(timeout time.Duration, proxyURL string) (*http.Client, error) {
	if s.customHTTPClient != nil {
		return s.customHTTPClient, nil
	}
	if timeout <= 0 {
		timeout = s.requestTimeout
	}
	return newOutboundHTTPClient(timeout, s.allowPrivateTargets, proxyURL)
}

func (s *TelegramBotService) callTelegramAPI(
	ctx context.Context,
	apiBase string,
	botToken string,
	proxyURL string,
	method string,
	payload any,
	timeout time.Duration,
) (json.RawMessage, error) {
	base := strings.TrimRight(strings.TrimSpace(apiBase), "/")
	if base == "" {
		base = DefaultTelegramAPIBase
	}
	if err := validateOutboundHTTPURL(base, s.allowPrivateTargets); err != nil {
		return nil, err
	}
	client, err := s.httpClientForBot(timeout, proxyURL)
	if err != nil {
		return nil, err
	}

	endpoint := fmt.Sprintf("%s/bot%s/%s", base, url.PathEscape(strings.TrimSpace(botToken)), method)
	var bodyReader io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		bodyReader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bodyReader)
	if err != nil {
		return nil, err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	return readTelegramResponse(resp, false)
}

// Both the managed bot and notification channels need the Bot API's own
// acknowledgement. Some relays return HTTP 200 even for ok:false responses.
func readTelegramResponse(resp *http.Response, allowEmpty bool) (json.RawMessage, error) {
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	httpOK := resp.StatusCode >= 200 && resp.StatusCode < 300
	var env telegramAPIResponse
	decoded := json.Unmarshal(raw, &env) == nil
	if httpOK && decoded && env.OK {
		return env.Result, nil
	}
	if allowEmpty && httpOK && len(bytes.TrimSpace(raw)) == 0 {
		// Preserve existing send-only relay support for empty 2xx responses.
		return nil, nil
	}
	code := env.ErrorCode
	if code == 0 {
		code = resp.StatusCode
		if httpOK {
			code = http.StatusBadGateway
		}
	}
	description := strings.TrimSpace(env.Description)
	if !decoded && !httpOK {
		description = strings.TrimSpace(string(raw))
	}
	if description == "" {
		description = "invalid Telegram API acknowledgement"
	}
	apiErr := &telegramAPIError{HTTPStatus: resp.StatusCode, ErrorCode: code, Description: description}
	if env.Parameters != nil {
		apiErr.RetryAfter = env.Parameters.RetryAfter
	}
	return nil, apiErr
}

func (s *TelegramBotService) callGetMe(ctx context.Context, apiBase, botToken, proxyURL string) (telegramUser, error) {
	raw, err := s.callTelegramAPI(ctx, apiBase, botToken, proxyURL, "getMe", nil, s.requestTimeout)
	if err != nil {
		return telegramUser{}, err
	}
	var user telegramUser
	if err := json.Unmarshal(raw, &user); err != nil {
		return telegramUser{}, fmt.Errorf("decode getMe result: %w", err)
	}
	return user, nil
}

func (s *TelegramBotService) callGetUpdates(ctx context.Context, apiBase, botToken, proxyURL string, offset int64, timeoutSec int) ([]telegramUpdate, error) {
	payload := map[string]any{
		"timeout":         timeoutSec,
		"allowed_updates": []string{"message", "callback_query"},
	}
	if offset > 0 {
		payload["offset"] = offset
	}
	httpTimeout := time.Duration(timeoutSec)*time.Second + s.requestTimeout
	raw, err := s.callTelegramAPI(ctx, apiBase, botToken, proxyURL, "getUpdates", payload, httpTimeout)
	if err != nil {
		return nil, err
	}
	var updates []telegramUpdate
	if len(raw) == 0 {
		return nil, nil
	}
	if err := json.Unmarshal(raw, &updates); err != nil {
		return nil, fmt.Errorf("decode getUpdates result: %w", err)
	}
	return updates, nil
}

func (s *TelegramBotService) callSetWebhook(ctx context.Context, apiBase, botToken, proxyURL, webhookURL, secretToken string) error {
	payload := map[string]any{
		"url":             webhookURL,
		"secret_token":    secretToken,
		"allowed_updates": []string{"message", "callback_query"},
	}
	_, err := s.callTelegramAPI(ctx, apiBase, botToken, proxyURL, "setWebhook", payload, s.requestTimeout)
	return err
}

func (s *TelegramBotService) callDeleteWebhook(ctx context.Context, apiBase, botToken, proxyURL string) error {
	_, err := s.callTelegramAPI(ctx, apiBase, botToken, proxyURL, "deleteWebhook", map[string]any{"drop_pending_updates": false}, s.requestTimeout)
	return err
}

func (s *TelegramBotService) callSetMyCommands(ctx context.Context, apiBase, botToken, proxyURL string) error {
	_, err := s.callTelegramAPI(ctx, apiBase, botToken, proxyURL, "setMyCommands", map[string]any{
		"commands": defaultTelegramCommands(),
	}, s.requestTimeout)
	return err
}

func (s *TelegramBotService) callSendMessage(ctx context.Context, apiBase, botToken, proxyURL string, payload map[string]any) error {
	_, err := s.callTelegramAPI(ctx, apiBase, botToken, proxyURL, "sendMessage", payload, s.requestTimeout)
	return err
}

func (s *TelegramBotService) callSendMessageReturningID(ctx context.Context, apiBase, botToken, proxyURL string, payload map[string]any) (int64, error) {
	raw, err := s.callTelegramAPI(ctx, apiBase, botToken, proxyURL, "sendMessage", payload, s.requestTimeout)
	if err != nil {
		return 0, err
	}
	var msg telegramMessage
	if err := json.Unmarshal(raw, &msg); err != nil {
		return 0, nil
	}
	return msg.MessageID, nil
}

func (s *TelegramBotService) callEditMessageText(ctx context.Context, apiBase, botToken, proxyURL string, payload map[string]any) error {
	_, err := s.callTelegramAPI(ctx, apiBase, botToken, proxyURL, "editMessageText", payload, s.requestTimeout)
	return err
}

func (s *TelegramBotService) callAnswerCallbackQuery(ctx context.Context, apiBase, botToken, proxyURL, callbackQueryID, text string, showAlert bool) error {
	payload := map[string]any{
		"callback_query_id": callbackQueryID,
	}
	if strings.TrimSpace(text) != "" {
		payload["text"] = truncateRunes(strings.TrimSpace(text), 190)
	}
	if showAlert {
		payload["show_alert"] = true
	}
	_, err := s.callTelegramAPI(ctx, apiBase, botToken, proxyURL, "answerCallbackQuery", payload, s.requestTimeout)
	return err
}

func cloneStringMap(src map[string]string) map[string]string {
	out := make(map[string]string, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}
