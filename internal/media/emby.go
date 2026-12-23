package media

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/chriscainx/AVDC/internal/config"
	"github.com/chriscainx/AVDC/internal/httpclient"
)

var mimeByExt = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".webp": "image/webp",
}

var reAliasSplit = regexp.MustCompile(`[,，()（）]`)

type EmbyPerson struct {
	ID        string            `json:"Id"`
	Name      string            `json:"Name"`
	ImageTags map[string]string `json:"ImageTags"`
}

type SyncedActor struct {
	Actor string `json:"actor"`
	File  string `json:"file"`
}

type EmbyClient struct {
	cfg  config.EmbyConfig
	http *httpclient.Client
}

func NewEmbyClient(cfg config.EmbyConfig, http *httpclient.Client) *EmbyClient {
	return &EmbyClient{cfg: cfg, http: http}
}

func (e *EmbyClient) BaseURL() string {
	raw := strings.TrimRight(strings.ReplaceAll(strings.TrimSpace(e.cfg.EmbyURL), "：", ":"), "/")
	if raw == "" {
		return ""
	}
	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		raw = "http://" + raw
	}
	return raw
}

func (e *EmbyClient) GetPersons() ([]EmbyPerson, error) {
	base := e.BaseURL()
	if base == "" || strings.TrimSpace(e.cfg.APIKey) == "" {
		return nil, nil
	}
	u := fmt.Sprintf("%s/emby/Persons?api_key=%s", base, url.QueryEscape(e.cfg.APIKey))
	resp, err := e.http.Do(http.MethodGet, u, nil, map[string]string{"X-Emby-Token": e.cfg.APIKey}, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("emby HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Items []EmbyPerson `json:"Items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	return payload.Items, nil
}

func (e *EmbyClient) UploadActorImage(actorID, picPath string) (bool, error) {
	base := e.BaseURL()
	if base == "" || strings.TrimSpace(e.cfg.APIKey) == "" {
		return false, nil
	}
	raw, err := os.ReadFile(picPath)
	if err != nil {
		return false, err
	}
	ext := strings.ToLower(filepath.Ext(picPath))
	ct := mimeByExt[ext]
	if ct == "" {
		ct = "image/jpeg"
	}
	encoded := base64.StdEncoding.EncodeToString(raw)
	u := fmt.Sprintf("%s/emby/Items/%s/Images/Primary?api_key=%s", base, url.PathEscape(actorID), url.QueryEscape(e.cfg.APIKey))
	headers := map[string]string{
		"X-Emby-Token": e.cfg.APIKey,
		"Content-Type": ct,
	}
	resp, err := e.http.Do(http.MethodPost, u, strings.NewReader(encoded), headers, nil)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode >= 200 && resp.StatusCode < 300, nil
}

func (e *EmbyClient) SyncActorFolder(actorDir string, dryRun bool) ([]SyncedActor, error) {
	entries, err := os.ReadDir(actorDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	available := make(map[string]string)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if _, ok := mimeByExt[ext]; ok {
			available[entry.Name()] = filepath.Join(actorDir, entry.Name())
		}
	}

	successDir := filepath.Join(actorDir, "Success")
	if !dryRun {
		_ = os.MkdirAll(successDir, 0o755)
	}

	persons, err := e.GetPersons()
	if err != nil {
		return nil, err
	}

	var matched []SyncedActor
	exts := []string{".jpg", ".jpeg", ".png", ".webp"}
	for _, actor := range persons {
		name := strings.TrimSpace(actor.Name)
		id := strings.TrimSpace(actor.ID)
		if name == "" || id == "" {
			continue
		}
		candidates := []string{name}
		for _, alias := range reAliasSplit.Split(name, -1) {
			if s := strings.TrimSpace(alias); s != "" {
				candidates = append(candidates, s)
			}
		}

		var picPath string
		for _, cand := range candidates {
			for _, ext := range exts {
				if p, ok := available[cand+ext]; ok {
					picPath = p
					break
				}
			}
			if picPath != "" {
				break
			}
		}
		if picPath == "" {
			continue
		}

		hasImage := len(actor.ImageTags) > 0
		_, alreadySynced := os.Stat(filepath.Join(successDir, filepath.Base(picPath)))
		if hasImage && alreadySynced == nil {
			continue
		}

		if dryRun {
			matched = append(matched, SyncedActor{Actor: name, File: filepath.Base(picPath)})
			continue
		}
		ok, err := e.UploadActorImage(id, picPath)
		if err == nil && ok {
			if raw, rErr := os.ReadFile(picPath); rErr == nil {
				_ = os.WriteFile(filepath.Join(successDir, filepath.Base(picPath)), raw, 0o644)
			}
			matched = append(matched, SyncedActor{Actor: name, File: filepath.Base(picPath)})
		}
	}
	return matched, nil
}
