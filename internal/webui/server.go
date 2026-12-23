package webui

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/chriscainx/AVDC/internal/config"
	"github.com/chriscainx/AVDC/internal/httpclient"
	"github.com/chriscainx/AVDC/internal/media"
	"github.com/chriscainx/AVDC/internal/model"
	"github.com/chriscainx/AVDC/internal/parser"
	"github.com/chriscainx/AVDC/internal/pipeline"
)

//go:embed assets/index.html
var indexHTML []byte

type StatusItem struct {
	Number   string `json:"number"`
	Filename string `json:"filename"`
	Status   string `json:"status"`
	Source   string `json:"source"`
	Message  string `json:"message"`
}

type StatusSnapshot struct {
	Version  string       `json:"version"`
	Running  bool         `json:"running"`
	Stopping bool         `json:"stopping"`
	Progress int          `json:"progress"`
	Total    int          `json:"total"`
	Logs     []string     `json:"logs"`
	Items    []StatusItem `json:"items"`
}

// State manages thread-safe background scraping state for the WebUI.
type State struct {
	ConfigPath string

	mu       sync.Mutex
	running  bool
	stopping bool
	cancel   context.CancelFunc
	progress int
	total    int
	logs     []string
	items    []StatusItem
}

func NewState(configPath string) *State {
	return &State{
		ConfigPath: configPath,
		logs:       []string{},
		items:      []StatusItem{},
	}
}

func (s *State) LoadConfig() (*config.AppConfig, error) {
	return config.LoadINI(s.ConfigPath)
}

func (s *State) SaveConfig(cfg *config.AppConfig) error {
	return cfg.SaveINI(s.ConfigPath)
}

func (s *State) AppendLog(msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logs = append(s.logs, msg)
	if len(s.logs) > 500 {
		s.logs = s.logs[len(s.logs)-500:]
	}
}

func (s *State) SetProgress(cur, tot int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.progress = cur
	s.total = tot
}

func (s *State) RecordItem(res model.ProcessResult) {
	s.mu.Lock()
	defer s.mu.Unlock()
	src := ""
	if res.Metadata != nil {
		src = res.Metadata.Source
	}
	s.items = append(s.items, StatusItem{
		Number:   res.Number,
		Filename: res.Filename,
		Status:   res.Status,
		Source:   src,
		Message:  res.Message,
	})
}

func (s *State) Snapshot() StatusSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	logsCopy := append([]string{}, s.logs...)
	itemsCopy := append([]StatusItem{}, s.items...)
	return StatusSnapshot{
		Version:  config.Version,
		Running:  s.running,
		Stopping: s.stopping,
		Progress: s.progress,
		Total:    s.total,
		Logs:     logsCopy,
		Items:    itemsCopy,
	}
}

func (s *State) StartScrape(path, site string) bool {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return false
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.running = true
	s.stopping = false
	s.cancel = cancel
	s.progress = 0
	s.total = 0
	s.logs = []string{}
	s.items = []StatusItem{}
	s.mu.Unlock()

	go func() {
		defer func() {
			cancel()
			s.mu.Lock()
			s.running = false
			s.stopping = false
			s.cancel = nil
			s.mu.Unlock()
		}()
		cfg, err := s.LoadConfig()
		if err != nil {
			s.AppendLog("[-] Failed to load config: " + err.Error())
			return
		}
		pipe, err := pipeline.New(cfg, nil, "", pipeline.Callbacks{
			OnLog:      s.AppendLog,
			OnProgress: s.SetProgress,
			OnItemDone: s.RecordItem,
		})
		if err != nil {
			s.AppendLog("[-] Failed to initialize pipeline: " + err.Error())
			return
		}
		pipe.ProcessDirectoryCtx(ctx, path, site)
	}()
	return true
}

func (s *State) StopScrape() bool {
	s.mu.Lock()
	if !s.running || s.cancel == nil {
		s.mu.Unlock()
		return false
	}
	s.stopping = true
	cancel := s.cancel
	s.mu.Unlock()

	s.AppendLog("[!] Stopping scrape task...")
	cancel()
	return true
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// NewHandler creates the HTTP handler serving the embedded WebUI and REST API.
func NewHandler(state *State) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/index.html" {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(indexHTML)
	})

	mux.HandleFunc("/api/config", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			cfg, err := state.LoadConfig()
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, cfg)
		case http.MethodPost:
			cfg, err := state.LoadConfig()
			if err != nil {
				cfg = config.DefaultConfig()
			}
			if err := json.NewDecoder(r.Body).Decode(cfg); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			if err := state.SaveConfig(cfg); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, cfg)
		default:
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		}
	})

	mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		writeJSON(w, http.StatusOK, state.Snapshot())
	})

	mux.HandleFunc("/api/parse", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		var req struct {
			Path string `json:"path"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		cfg, _ := state.LoadConfig()
		target := strings.TrimSpace(req.Path)
		if target == "" {
			target = cfg.Media.MediaPath
		}
		var files []string
		if st, err := os.Stat(target); err == nil && !st.IsDir() {
			files = []string{target}
		} else if target != "" {
			files = parser.DiscoverMovies(target, cfg.Media.MediaExtensions(), cfg.Escape.Folders)
		}
		items := make([]model.MediaFileInfo, 0, len(files))
		for _, f := range files {
			items = append(items, parser.ParseMediaFile(f, cfg))
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})

	mux.HandleFunc("/api/scrape/start", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		var req struct {
			Path string `json:"path"`
			Site string `json:"site"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if !state.StartScrape(strings.TrimSpace(req.Path), strings.TrimSpace(req.Site)) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "scrape already running"})
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]bool{"started": true})
	})

	mux.HandleFunc("/api/scrape/stop", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		if !state.StopScrape() {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "no scrape running"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"stopping": true})
	})

	mux.HandleFunc("/api/emby/sync", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		var req struct {
			ActorDir string `json:"actor_dir"`
			DryRun   *bool  `json:"dry_run"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		actorDir := strings.TrimSpace(req.ActorDir)
		if actorDir == "" {
			actorDir = "Actor"
		}
		dryRun := true
		if req.DryRun != nil {
			dryRun = *req.DryRun
		}
		cfg, _ := state.LoadConfig()
		httpClient, err := httpclient.NewFromConfig(cfg)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		emby := media.NewEmbyClient(cfg.Emby, httpClient)
		matched, err := emby.SyncActorFolder(actorDir, dryRun)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if matched == nil {
			matched = []media.SyncedActor{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": matched})
	})

	return mux
}

// ListenAvailable binds host starting at preferredPort, falling back to an OS-assigned port if busy.
func ListenAvailable(host string, preferredPort int) (net.Listener, int, error) {
	for offset := 0; offset < 20; offset++ {
		port := preferredPort + offset
		ln, err := net.Listen("tcp", fmt.Sprintf("%s:%d", host, port))
		if err == nil {
			return ln, port, nil
		}
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("%s:0", host))
	if err != nil {
		return nil, 0, err
	}
	return ln, ln.Addr().(*net.TCPAddr).Port, nil
}

// EnsureDefaultConfig ensures config.ini exists on first launch.
func EnsureDefaultConfig(path string) {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		_ = config.DefaultConfig().SaveINI(path)
	}
}
