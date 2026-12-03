package services

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"novelhub/internal/dtos/request"
	"novelhub/internal/dtos/response"
	"novelhub/internal/models"
	"novelhub/internal/repositories"
	"novelhub/pkg/apperrors"
	"novelhub/pkg/jsonx"
	"novelhub/pkg/mailer"
	"novelhub/pkg/netx"
	"novelhub/pkg/worker"
)

type WebhookService interface {
	Create(ctx context.Context, req *request.CreateWebhookDto) (*response.WebhookResponse, error)
	GetByID(ctx context.Context, id string) (*response.WebhookResponse, error)
	ListAll(ctx context.Context, limit, offset int64) ([]*response.WebhookResponse, int64, error)
	Update(ctx context.Context, id string, req *request.UpdateWebhookDto) (*response.WebhookResponse, error)
	Delete(ctx context.Context, id string) error
	TestPing(ctx context.Context, id string) error
	DispatchEvent(ctx context.Context, eventType string, payload any)
	ExecuteDispatch(ctx context.Context, webhookID, eventType string, payloadBytes []byte) error
}

type webhookService struct {
	repo       repositories.WebhookRepository
	jobQueue   *worker.Queue
	httpClient *http.Client
	settings   SettingsService
}

func NewWebhookService(repo repositories.WebhookRepository, jobQueue *worker.Queue, settings ...SettingsService) WebhookService {
	var settingsService SettingsService
	if len(settings) > 0 {
		settingsService = settings[0]
	}
	return &webhookService{
		repo:       repo,
		jobQueue:   jobQueue,
		httpClient: netx.NewSafeHTTPClient(10 * time.Second),
		settings:   settingsService,
	}
}

func validateTarget(templateType string, target string) error {
	if templateType == webhookTemplateEmail {
		if _, err := mailer.ParseRecipients(target); err != nil {
			return apperrors.New(apperrors.ErrBadRequest, err.Error())
		}
		return nil
	}
	scheme := strings.ToLower(strings.SplitN(target, ":", 2)[0])
	if scheme != "http" && scheme != "https" {
		return apperrors.New(apperrors.ErrBadRequest, "webhook URL must use http or https")
	}
	return nil
}

func (s *webhookService) Create(ctx context.Context, req *request.CreateWebhookDto) (*response.WebhookResponse, error) {
	id := uuid.Must(uuid.NewV7()).String()
	templateType := strings.ToLower(req.TemplateType)
	if templateType == "" {
		templateType = "generic"
	}
	if err := validateTarget(templateType, req.URL); err != nil {
		return nil, err
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	entity := &models.WebhookEntity{
		ID:            id,
		Name:          req.Name,
		URL:           req.URL,
		TemplateType:  templateType,
		Secret:        req.Secret,
		CustomHeaders: req.CustomHeaders,
		Events:        req.Events,
		IsActive:      isActive,
	}

	created, err := s.repo.Create(ctx, entity)
	if err != nil {
		return nil, err
	}
	return created.ToResponse(), nil
}

func (s *webhookService) GetByID(ctx context.Context, id string) (*response.WebhookResponse, error) {
	entity, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, apperrors.New(apperrors.ErrNotFound, "webhook not found")
	}
	return entity.ToResponse(), nil
}

func (s *webhookService) ListAll(ctx context.Context, limit, offset int64) ([]*response.WebhookResponse, int64, error) {
	entities, err := s.repo.ListAll(ctx, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	count, err := s.repo.Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	res := make([]*response.WebhookResponse, len(entities))
	for i, entity := range entities {
		res[i] = entity.ToResponse()
	}
	return res, count, nil
}

func (s *webhookService) Update(ctx context.Context, id string, req *request.UpdateWebhookDto) (*response.WebhookResponse, error) {
	_, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, apperrors.New(apperrors.ErrNotFound, "webhook not found")
	}

	templateType := strings.ToLower(req.TemplateType)
	if templateType == "" {
		templateType = "generic"
	}
	if err := validateTarget(templateType, req.URL); err != nil {
		return nil, err
	}

	entity := &models.WebhookEntity{
		ID:            id,
		Name:          req.Name,
		URL:           req.URL,
		TemplateType:  templateType,
		Secret:        req.Secret,
		CustomHeaders: req.CustomHeaders,
		Events:        req.Events,
		IsActive:      req.IsActive,
	}

	updated, err := s.repo.Update(ctx, entity)
	if err != nil {
		return nil, err
	}
	return updated.ToResponse(), nil
}

func (s *webhookService) Delete(ctx context.Context, id string) error {
	_, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return apperrors.New(apperrors.ErrNotFound, "webhook not found")
	}
	return s.repo.Delete(ctx, id)
}

func (s *webhookService) TestPing(ctx context.Context, id string) error {
	wh, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return apperrors.New(apperrors.ErrNotFound, "webhook not found")
	}

	pingPayload := map[string]any{
		"message":   "Ping test from NovelHub",
		"timestamp": time.Now().Unix(),
	}

	payloadBytes, err := jsonx.Marshal(pingPayload)
	if err != nil {
		return err
	}

	return s.sendHTTPRequest(ctx, wh, "ping.test", payloadBytes)
}

func (s *webhookService) DispatchEvent(ctx context.Context, eventType string, payload any) {
	if s.jobQueue == nil {
		return
	}

	var activeWebhooks []*models.WebhookEntity
	limit := int64(100)
	offset := int64(0)
	for {
		page, err := s.repo.ListActive(ctx, limit, offset)
		if err != nil || len(page) == 0 {
			break
		}
		activeWebhooks = append(activeWebhooks, page...)
		if int64(len(page)) < limit {
			break
		}
		offset += limit
	}
	if len(activeWebhooks) == 0 {
		return
	}

	payloadBytes, err := jsonx.Marshal(payload)
	if err != nil {
		return
	}

	for _, wh := range activeWebhooks {
		if !s.supportsEvent(wh.Events, eventType) {
			continue
		}

		jobPayload, _ := jsonx.Marshal(map[string]any{
			"webhook_id": wh.ID,
			"event_type": eventType,
			"data":       string(payloadBytes),
		})

		if err := s.jobQueue.Enqueue(ctx, worker.Job{
			ID:      uuid.Must(uuid.NewV7()).String(),
			Type:    "webhook.dispatch",
			Payload: string(jobPayload),
		}); err != nil {
			log.Error().Err(err).Str("webhook_id", wh.ID).Msg("failed to queue webhook")
		}
	}
}

func (s *webhookService) ExecuteDispatch(ctx context.Context, webhookID, eventType string, payloadBytes []byte) error {
	wh, err := s.repo.GetByID(ctx, webhookID)
	if err != nil || !wh.IsActive {
		return nil
	}
	return s.sendHTTPRequest(ctx, wh, eventType, payloadBytes)
}

func (s *webhookService) supportsEvent(events []string, event string) bool {
	for _, e := range events {
		if e == "*" || e == event {
			return true
		}
	}
	return false
}

func (s *webhookService) sendHTTPRequest(ctx context.Context, wh *models.WebhookEntity, eventType string, rawPayloadBytes []byte) error {
	if wh.TemplateType == webhookTemplateEmail {
		return s.sendEmail(ctx, wh, eventType, rawPayloadBytes)
	}
	formattedBody, contentType := s.formatBodyByTemplate(wh.TemplateType, eventType, rawPayloadBytes)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, wh.URL, bytes.NewReader(formattedBody))
	if err != nil {
		return fmt.Errorf("failed to create http request: %w", err)
	}

	req.Header.Set("Content-Type", contentType)
	req.Header.Set("User-Agent", "NovelHub-Webhook/1.0")
	req.Header.Set("X-NovelHub-Event", eventType)

	if wh.Secret != nil && *wh.Secret != "" {
		mac := hmac.New(sha256.New, []byte(*wh.Secret))
		mac.Write(formattedBody)
		signature := hex.EncodeToString(mac.Sum(nil))
		req.Header.Set("X-NovelHub-Signature", "sha256="+signature)
	}

	if wh.CustomHeaders != nil && *wh.CustomHeaders != "" {
		var headers map[string]string
		if err := jsonx.UnmarshalString(*wh.CustomHeaders, &headers); err == nil {
			for k, v := range headers {
				kl := strings.ToLower(strings.TrimSpace(k))
				if kl == "host" || kl == "content-type" || kl == "user-agent" ||
					kl == "x-novelhub-event" || kl == "x-novelhub-signature" ||
					kl == "authorization" || kl == "cookie" || kl == "content-length" ||
					kl == "connection" || kl == "accept-encoding" {
					continue
				}
				req.Header.Set(k, v)
			}
		}
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("webhook request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		bodySnippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("webhook endpoint returned HTTP status %d: %s", resp.StatusCode, string(bodySnippet))
	}

	return nil
}

func BuildBookWebhookPayload(book *models.BookEntity) map[string]any {
	if book == nil {
		return map[string]any{}
	}

	payload := map[string]any{
		"id":         book.ID,
		"title":      book.Title,
		"library_id": book.LibraryID,
		"status":     book.Status,
		"created_at": book.CreatedAt,
		"updated_at": book.UpdatedAt,
	}

	if book.AuthorName != nil && *book.AuthorName != "" {
		payload["author"] = *book.AuthorName
	}
	if book.Description != nil && *book.Description != "" {
		payload["description"] = *book.Description
	}
	if book.CoverURL != nil && *book.CoverURL != "" {
		payload["cover_url"] = *book.CoverURL
	}

	if book.MetadataJSON != nil && *book.MetadataJSON != "" {
		var meta struct {
			Creator     string   `json:"creator"`
			Creators    []string `json:"creators"`
			Description string   `json:"description"`
			Publisher   string   `json:"publisher"`
			Publishers  []string `json:"publishers"`
			Language    string   `json:"language"`
			Date        string   `json:"date"`
			Series      string   `json:"series"`
			SeriesIndex string   `json:"seriesIndex"`
			Subject     any      `json:"subject"`
		}
		if err := jsonx.UnmarshalString(*book.MetadataJSON, &meta); err == nil {
			if _, exists := payload["author"]; !exists {
				if meta.Creator != "" {
					payload["author"] = meta.Creator
				} else if len(meta.Creators) > 0 {
					payload["author"] = strings.Join(meta.Creators, ", ")
				}
			}
			if _, exists := payload["description"]; !exists && meta.Description != "" {
				payload["description"] = meta.Description
			}
			pub := strings.TrimSpace(meta.Publisher)
			if pub == "" && len(meta.Publishers) > 0 {
				pub = strings.Join(meta.Publishers, ", ")
			}
			if pub != "" {
				payload["publisher"] = pub
			}
			if meta.Language != "" {
				payload["language"] = meta.Language
			}
			if meta.Date != "" {
				payload["date"] = meta.Date
			}
			if meta.Series != "" {
				payload["series"] = meta.Series
			}
			if meta.SeriesIndex != "" {
				payload["series_index"] = meta.SeriesIndex
			}

			var tags []string
			switch v := meta.Subject.(type) {
			case string:
				if v != "" {
					tags = []string{v}
				}
			case []any:
				for _, item := range v {
					if str, ok := item.(string); ok && str != "" {
						tags = append(tags, str)
					}
				}
			}
			if len(tags) > 0 {
				payload["tags"] = tags
			}
		}
	}

	return payload
}

func (s *webhookService) formatBodyByTemplate(templateType, eventType string, rawPayloadBytes []byte) ([]byte, string) {
	var rawData map[string]any
	_ = jsonx.Unmarshal(rawPayloadBytes, &rawData)

	switch templateType {
	case "discord":
		eventTitles := map[string]string{
			"book.created":      "📚 New Book Added",
			"book.deleted":      "🗑️ Book Deleted",
			"metadata.updated":  "📝 Book Metadata Updated",
			"reading.completed": "🎉 Reading Completed",
			"job.failed":        "⚠️ Background Job Failed",
			"request.created":   "🙏 New Book Request",
			"request.approved":  "👍 Book Request Approved",
			"request.fulfilled": "✅ Book Request Fulfilled",
			"request.rejected":  "❌ Book Request Declined",
		}
		titleText, ok := eventTitles[eventType]
		if !ok {
			titleText = fmt.Sprintf("📚 NovelHub Notification: %s", eventType)
		}

		color := 3447003
		switch eventType {
		case "book.deleted", "request.rejected":
			color = 15158332
		case "reading.completed", "request.fulfilled":
			color = 3066993
		case "metadata.updated", "request.created":
			color = 15844367
		case "request.approved":
			color = 3447003
		case "job.failed":
			color = 15158332
		}

		if customHex, ok := rawData["_embed_color"].(string); ok && strings.TrimSpace(customHex) != "" {
			hexStr := strings.TrimPrefix(customHex, "#")
			if parsedColor, err := strconv.ParseInt(hexStr, 16, 64); err == nil {
				color = int(parsedColor)
			}
		}

		embed := map[string]any{
			"title":     titleText,
			"color":     color,
			"timestamp": time.Now().Format(time.RFC3339),
			"footer": map[string]string{
				"text": fmt.Sprintf("NovelHub • Event: %s", eventType),
			},
		}

		titleTmpl := "📚 {title}"
		if customTmpl, ok := rawData["_title_template"].(string); ok && strings.TrimSpace(customTmpl) != "" {
			titleTmpl = customTmpl
		}

		if bookTitle, ok := rawData["title"].(string); ok && bookTitle != "" {
			embed["title"] = strings.ReplaceAll(titleTmpl, "{title}", bookTitle)
		}

		if desc, ok := rawData["description"].(string); ok && strings.TrimSpace(desc) != "" {
			descClean := strings.TrimSpace(desc)
			if len(descClean) > 500 {
				descClean = descClean[:497] + "..."
			}
			embed["description"] = descClean
		}

		if coverURL, ok := rawData["cover_url"].(string); ok && strings.TrimSpace(coverURL) != "" {
			embed["thumbnail"] = map[string]string{
				"url": coverURL,
			}
		}

		labels := map[string]string{
			"author":    "👤 Author",
			"publisher": "🏢 Publisher",
			"language":  "🌐 Language",
			"series":    "📖 Series",
			"date":      "📅 Release Date",
			"tags":      "🏷️ Tags",
			"event":     "⚡ Event",
		}
		if customLabels, ok := rawData["_field_labels"].(map[string]any); ok {
			for k, v := range customLabels {
				if str, ok := v.(string); ok && strings.TrimSpace(str) != "" {
					labels[k] = str
				}
			}
		}

		var fields []map[string]any
		if author, ok := rawData["author"].(string); ok && author != "" {
			fields = append(fields, map[string]any{"name": labels["author"], "value": author, "inline": true})
		}
		if publisher, ok := rawData["publisher"].(string); ok && publisher != "" {
			fields = append(fields, map[string]any{"name": labels["publisher"], "value": publisher, "inline": true})
		}
		if lang, ok := rawData["language"].(string); ok && lang != "" {
			fields = append(fields, map[string]any{"name": labels["language"], "value": lang, "inline": true})
		}
		if series, ok := rawData["series"].(string); ok && series != "" {
			seriesVal := series
			if idx, ok := rawData["series_index"].(string); ok && idx != "" {
				seriesVal += fmt.Sprintf(" (Vol. %s)", idx)
			}
			fields = append(fields, map[string]any{"name": labels["series"], "value": seriesVal, "inline": true})
		}
		if dateVal, ok := rawData["date"].(string); ok && dateVal != "" {
			fields = append(fields, map[string]any{"name": labels["date"], "value": dateVal, "inline": true})
		}
		if tags, ok := rawData["tags"].([]any); ok && len(tags) > 0 {
			var tagStrs []string
			for _, t := range tags {
				if ts, ok := t.(string); ok {
					tagStrs = append(tagStrs, ts)
				}
			}
			if len(tagStrs) > 0 {
				fields = append(fields, map[string]any{"name": labels["tags"], "value": strings.Join(tagStrs, ", "), "inline": false})
			}
		}
		fields = append(fields, map[string]any{"name": labels["event"], "value": fmt.Sprintf("`%s`", eventType), "inline": true})

		embed["fields"] = fields

		discordMsg := map[string]any{
			"embeds": []map[string]any{embed},
		}
		b, _ := jsonx.Marshal(discordMsg)
		return b, "application/json"

	case "telegram":
		bookTitle, _ := rawData["title"].(string)
		author, _ := rawData["author"].(string)
		publisher, _ := rawData["publisher"].(string)
		lang, _ := rawData["language"].(string)
		series, _ := rawData["series"].(string)
		desc, _ := rawData["description"].(string)

		var sb strings.Builder
		fmt.Fprintf(&sb, "<b>📚 NovelHub Event: %s</b>\n", eventType)
		if bookTitle != "" {
			fmt.Fprintf(&sb, "<b>📖 Book:</b> %s\n", bookTitle)
		}
		if author != "" {
			fmt.Fprintf(&sb, "<b>👤 Author:</b> %s\n", author)
		}
		if publisher != "" {
			fmt.Fprintf(&sb, "<b>🏢 Publisher:</b> %s\n", publisher)
		}
		if lang != "" {
			fmt.Fprintf(&sb, "<b>🌐 Language:</b> %s\n", lang)
		}
		if series != "" {
			fmt.Fprintf(&sb, "<b>📖 Series:</b> %s\n", series)
		}
		if desc != "" {
			descClean := strings.TrimSpace(desc)
			if len(descClean) > 250 {
				descClean = descClean[:247] + "..."
			}
			fmt.Fprintf(&sb, "<b>📝 Description:</b> %s\n", descClean)
		}

		telegramMsg := map[string]any{
			"text":       sb.String(),
			"parse_mode": "HTML",
		}
		b, _ := jsonx.Marshal(telegramMsg)
		return b, "application/json"

	case "slack":
		bookTitle, _ := rawData["title"].(string)
		author, _ := rawData["author"].(string)
		publisher, _ := rawData["publisher"].(string)
		lang, _ := rawData["language"].(string)

		mrkdwn := fmt.Sprintf("*📚 NovelHub: %s*\n*Book:* %s\n*Author:* %s\n*Publisher:* %s\n*Language:* %s",
			eventType, bookTitle, author, publisher, lang)

		section := map[string]any{
			"type": "section",
			"text": map[string]string{
				"type": "mrkdwn",
				"text": mrkdwn,
			},
		}

		if coverURL, ok := rawData["cover_url"].(string); ok && strings.TrimSpace(coverURL) != "" {
			section["accessory"] = map[string]string{
				"type":      "image",
				"image_url": coverURL,
				"alt_text":  bookTitle,
			}
		}

		slackMsg := map[string]any{
			"blocks": []map[string]any{section},
		}
		b, _ := jsonx.Marshal(slackMsg)
		return b, "application/json"

	default:
		genericEnvelope := map[string]any{
			"event":     eventType,
			"timestamp": time.Now().Unix(),
			"data":      rawData,
		}
		b, _ := jsonx.Marshal(genericEnvelope)
		return b, "application/json"
	}
}
