package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// TelegramConfig guarda as definições da ponte Telegram -> Ingestão CWA.
type TelegramConfig struct {
	Enabled       bool   `json:"enabled"`
	BotToken      string `json:"bot_token"`
	AllowedChatID int64  `json:"allowed_chat_id"`
}

// TelegramBridge faz long-polling à API oficial do Telegram e descarrega livros enviados para a pasta de ingestão.
type TelegramBridge struct {
	mu            sync.RWMutex
	configPath    string
	ingestDir     string
	cfg           TelegramConfig
	client        *http.Client
	ingestedCount int
	lastError     string
	running       bool
}

var allowedTelegramExts = map[string]bool{
	".epub": true, ".pdf": true, ".mobi": true, ".azw3": true, ".cbz": true, ".cbr": true,
}

func NewTelegramBridge(configPath, ingestDir string) *TelegramBridge {
	tb := &TelegramBridge{
		configPath: configPath,
		ingestDir:  ingestDir,
		client:     &http.Client{Timeout: 40 * time.Second},
	}
	if b, err := os.ReadFile(configPath); err == nil {
		_ = json.Unmarshal(b, &tb.cfg)
	}
	return tb
}

func (tb *TelegramBridge) PublicStatus() map[string]any {
	tb.mu.RLock()
	defer tb.mu.RUnlock()
	return map[string]any{
		"enabled":         tb.cfg.Enabled,
		"has_token":       tb.cfg.BotToken != "",
		"allowed_chat_id": tb.cfg.AllowedChatID,
		"running":         tb.running,
		"ingested_count":  tb.ingestedCount,
		"last_error":      tb.lastError,
	}
}

func (tb *TelegramBridge) SaveConfig(enabled bool, botToken string, allowedChatID int64) error {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	tok := strings.TrimSpace(botToken)
	if tok == "" {
		tok = tb.cfg.BotToken
	}
	tb.cfg = TelegramConfig{
		Enabled:       enabled,
		BotToken:      tok,
		AllowedChatID: allowedChatID,
	}
	tb.lastError = ""
	if tb.configPath == "" {
		return nil
	}
	_ = os.MkdirAll(filepath.Dir(tb.configPath), 0o755)
	b, err := json.MarshalIndent(tb.cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(tb.configPath, b, 0o600)
}

func (tb *TelegramBridge) Start(ctx context.Context) {
	go func() {
		var offset int64
		var clearedWebhookFor string
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}

			tb.mu.RLock()
			enabled := tb.cfg.Enabled
			tok := tb.cfg.BotToken
			allowedChat := tb.cfg.AllowedChatID
			tb.mu.RUnlock()

			if !enabled || tok == "" {
				tb.mu.Lock()
				tb.running = false
				tb.mu.Unlock()
				select {
				case <-ctx.Done():
					return
				case <-time.After(4 * time.Second):
					continue
				}
			}

			if clearedWebhookFor != tok {
				_ = tb.deleteWebhook(ctx, tok)
				clearedWebhookFor = tok
			}

			tb.mu.Lock()
			tb.running = true
			tb.mu.Unlock()

			nextOffset, err := tb.pollOnce(ctx, tok, allowedChat, offset)
			if err != nil {
				if strings.Contains(strings.ToLower(err.Error()), "webhook") {
					_ = tb.deleteWebhook(ctx, tok)
				}
				tb.mu.Lock()
				tb.lastError = err.Error()
				tb.mu.Unlock()
				select {
				case <-ctx.Done():
					return
				case <-time.After(5 * time.Second):
				}
				continue
			}
			tb.mu.Lock()
			tb.lastError = ""
			tb.mu.Unlock()
			offset = nextOffset
		}
	}()
}

func (tb *TelegramBridge) deleteWebhook(ctx context.Context, token string) error {
	u := fmt.Sprintf("https://api.telegram.org/bot%s/deleteWebhook", url.PathEscape(token))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, nil)
	if err != nil {
		return err
	}
	resp, err := tb.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return nil
}

func (tb *TelegramBridge) pollOnce(ctx context.Context, token string, allowedChatID, offset int64) (int64, error) {
	u := fmt.Sprintf("https://api.telegram.org/bot%s/getUpdates?timeout=20&offset=%d", url.PathEscape(token), offset)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return offset, err
	}
	resp, err := tb.client.Do(req)
	if err != nil {
		return offset, err
	}
	defer resp.Body.Close()

	var updates struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
		Result      []struct {
			UpdateID int64 `json:"update_id"`
			Message  *struct {
				Chat struct {
					ID int64 `json:"id"`
				} `json:"chat"`
				Text     string `json:"text"`
				Document *struct {
					FileID   string `json:"file_id"`
					FileName string `json:"file_name"`
					FileSize int64  `json:"file_size"`
				} `json:"document"`
			} `json:"message"`
		} `json:"result"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&updates); err != nil {
		return offset, err
	}
	if !updates.OK {
		if updates.Description == "" {
			updates.Description = fmt.Sprintf("Telegram API HTTP %d", resp.StatusCode)
		}
		return offset, fmt.Errorf("%s", updates.Description)
	}

	tb.mu.Lock()
	tb.lastError = ""
	tb.mu.Unlock()

	for _, up := range updates.Result {
		if up.UpdateID >= offset {
			offset = up.UpdateID + 1
		}
		if up.Message == nil {
			continue
		}
		chatID := up.Message.Chat.ID
		if allowedChatID != 0 && chatID != allowedChatID {
			continue
		}

		txt := strings.TrimSpace(up.Message.Text)
		if txt == "/start" || txt == "/id" {
			tb.reply(ctx, token, chatID, fmt.Sprintf("📚 Calibre-Web Automated ligado! O teu Chat ID é: %d\nEnvia ou encaminha ficheiros EPUB/PDF/MOBI/CBZ para os adicionar à biblioteca.", chatID))
			continue
		}

		if up.Message.Document != nil {
			doc := up.Message.Document
			ext := strings.ToLower(filepath.Ext(doc.FileName))
			if !allowedTelegramExts[ext] {
				tb.reply(ctx, token, chatID, "Formato ignorado. Envia apenas ficheiros EPUB, PDF, MOBI, AZW3, CBZ ou CBR.")
				continue
			}
			if doc.FileSize > 150*1024*1024 {
				tb.reply(ctx, token, chatID, "Ficheiro demasiado grande (máximo 150 MB).")
				continue
			}
			savedName, err := tb.downloadTelegramFile(ctx, token, doc.FileID, doc.FileName)
			if err != nil {
				log.Printf("[TelegramIngest] Erro ao descarregar %s: %v", doc.FileName, err)
				tb.reply(ctx, token, chatID, fmt.Sprintf("❌ Erro ao guardar %s: %v", doc.FileName, err))
				continue
			}
			tb.mu.Lock()
			tb.ingestedCount++
			tb.mu.Unlock()
			msg := fmt.Sprintf("✅ Livro enviado para a pasta de ingestão CWA: %s", savedName)
			if allowedChatID == 0 {
				msg += fmt.Sprintf("\n(Dica: define o Chat ID %d nas definições para restringir o bot apenas a ti.)", chatID)
			}
			tb.reply(ctx, token, chatID, msg)
		}
	}
	return offset, nil
}

func (tb *TelegramBridge) downloadTelegramFile(ctx context.Context, token, fileID, origName string) (string, error) {
	u := fmt.Sprintf("https://api.telegram.org/bot%s/getFile?file_id=%s", url.PathEscape(token), url.QueryEscape(fileID))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	resp, err := tb.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var gf struct {
		OK     bool `json:"ok"`
		Result struct {
			FilePath string `json:"file_path"`
		} `json:"result"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&gf); err != nil || !gf.OK || gf.Result.FilePath == "" {
		return "", fmt.Errorf("falha ao obter file_path do Telegram")
	}

	dlURL := fmt.Sprintf("https://api.telegram.org/file/bot%s/%s", url.PathEscape(token), strings.TrimLeft(gf.Result.FilePath, "/"))
	dlReq, err := http.NewRequestWithContext(ctx, http.MethodGet, dlURL, nil)
	if err != nil {
		return "", err
	}
	dlResp, err := tb.client.Do(dlReq)
	if err != nil {
		return "", err
	}
	defer dlResp.Body.Close()
	if dlResp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d ao transferir ficheiro", dlResp.StatusCode)
	}

	safeName := filepath.Base(strings.TrimSpace(origName))
	if safeName == "" || safeName == "." || safeName == ".." {
		safeName = "telegram_book" + filepath.Ext(gf.Result.FilePath)
	}
	if err := os.MkdirAll(tb.ingestDir, 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(tb.ingestDir, safeName)
	tmp := dest + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	_, copyErr := io.Copy(f, io.LimitReader(dlResp.Body, 150*1024*1024))
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(tmp)
		return "", copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmp)
		return "", closeErr
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return safeName, nil
}

func (tb *TelegramBridge) reply(ctx context.Context, token string, chatID int64, text string) {
	u := fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", url.PathEscape(token))
	form := url.Values{
		"chat_id": {fmt.Sprintf("%d", chatID)},
		"text":    {text},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(form.Encode()))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := tb.client.Do(req)
	if err == nil {
		resp.Body.Close()
	}
}
