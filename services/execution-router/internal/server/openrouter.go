package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

func openRouterImage(ctx context.Context, apiKey, model, prompt, negative string) ([]byte, string, error) {
	if strings.TrimSpace(apiKey) == "" {
		return nil, "", errors.New("missing OPENROUTER_API_KEY")
	}
	body := map[string]interface{}{
		"model": model,
		"messages": []map[string]string{
			{"role": "user", "content": buildUserContent(prompt, negative)},
		},
		"modalities": []string{"image", "text"},
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://openrouter.ai/api/v1/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 120 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("openrouter http %d: %s", resp.StatusCode, string(b))
	}

	urls, err := extractImageURLs(b)
	if err != nil {
		return nil, "", err
	}
	for _, u := range urls {
		img, err := fetchImagePayload(ctx, u)
		if err == nil && len(img) > 0 {
			return img, model, nil
		}
	}
	return nil, "", errors.New("openrouter: no decodable image in response")
}

func buildUserContent(prompt, negative string) string {
	p := strings.TrimSpace(prompt)
	if negative == "" {
		return "Generate an image: " + p
	}
	return fmt.Sprintf("Generate an image: %s\nAvoid: %s", p, negative)
}

func extractImageURLs(raw []byte) ([]string, error) {
	var root map[string]interface{}
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, err
	}
	choices, ok := root["choices"].([]interface{})
	if !ok || len(choices) == 0 {
		return nil, errors.New("openrouter: empty choices")
	}
	msg, ok := choices[0].(map[string]interface{})["message"].(map[string]interface{})
	if !ok {
		return nil, errors.New("openrouter: missing message")
	}
	images, ok := msg["images"].([]interface{})
	if !ok {
		return nil, errors.New("openrouter: no images")
	}
	var out []string
	for _, im := range images {
		imMap, ok := im.(map[string]interface{})
		if !ok {
			continue
		}
		iu, ok := imMap["image_url"].(map[string]interface{})
		if !ok {
			continue
		}
		if u, ok := iu["url"].(string); ok && u != "" {
			out = append(out, u)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("openrouter: no image urls")
	}
	return out, nil
}

func fetchImagePayload(ctx context.Context, u string) ([]byte, error) {
	u = strings.TrimSpace(u)
	if u == "" {
		return nil, errors.New("empty url")
	}
	if strings.HasPrefix(u, "data:image/") {
		return decodeDataURL(u)
	}
	if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		client := &http.Client{Timeout: 120 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			slurp, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
			return nil, fmt.Errorf("fetch image: http %d: %s", resp.StatusCode, string(slurp))
		}
		return io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	}
	return nil, errors.New("unsupported image reference")
}

func decodeDataURL(u string) ([]byte, error) {
	idx := strings.IndexByte(u, ',')
	if idx < 0 {
		return nil, errors.New("invalid data url")
	}
	meta, b64 := u[:idx], u[idx+1:]
	if !strings.HasPrefix(meta, "data:image/") || !strings.HasSuffix(meta, ";base64") {
		return nil, errors.New("unsupported data url encoding")
	}
	return base64.StdEncoding.DecodeString(b64)
}
