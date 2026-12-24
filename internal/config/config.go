package config

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const Version = "5.1.0"

type CommonConfig struct {
	MainMode            int    `json:"main_mode"`
	FailedOutputFolder  string `json:"failed_output_folder"`
	SuccessOutputFolder string `json:"success_output_folder"`
	FailedFileMove      bool   `json:"failed_file_move"`
	SoftLink            bool   `json:"soft_link"`
	ShowPoster          bool   `json:"show_poster"`
	Website             string `json:"website"`
}

type ProxyConfig struct {
	Type    string `json:"type"`
	Proxy   string `json:"proxy"`
	Timeout int    `json:"timeout"`
	Retry   int    `json:"retry"`
}

type HTTPConfig struct {
	Backend     string `json:"backend"`
	Impersonate string `json:"impersonate"`
}

type RateLimitConfig struct {
	Default float64 `json:"default"`
	JavDB   float64 `json:"javdb"`
	JavBus  float64 `json:"javbus"`
	Jav321  float64 `json:"jav321"`
	DMM     float64 `json:"dmm"`
	MGStage float64 `json:"mgstage"`
	AVSOX   float64 `json:"avsox"`
	XCity   float64 `json:"xcity"`
}

func (r RateLimitConfig) ForSite(site string) float64 {
	switch strings.ToLower(strings.TrimSpace(site)) {
	case "javdb":
		return r.JavDB
	case "javbus":
		return r.JavBus
	case "jav321":
		return r.Jav321
	case "dmm":
		return r.DMM
	case "mgstage":
		return r.MGStage
	case "avsox":
		return r.AVSOX
	case "xcity":
		return r.XCity
	default:
		return r.Default
	}
}

type CookiesConfig struct {
	JavBus  string `json:"javbus"`
	JavDB   string `json:"javdb"`
	DMM     string `json:"dmm"`
	MGStage string `json:"mgstage"`
	Jav321  string `json:"jav321"`
	AVSOX   string `json:"avsox"`
	XCity   string `json:"xcity"`
}

func (c CookiesConfig) ForSite(site string) string {
	switch strings.ToLower(strings.TrimSpace(site)) {
	case "javbus":
		return c.JavBus
	case "javdb":
		return c.JavDB
	case "dmm":
		return c.DMM
	case "mgstage":
		return c.MGStage
	case "jav321":
		return c.Jav321
	case "avsox":
		return c.AVSOX
	case "xcity":
		return c.XCity
	default:
		return ""
	}
}

type DomainsConfig struct {
	JavBus   string `json:"javbus"`
	JavBusUS string `json:"javbus_us"`
	JavDB    string `json:"javdb"`
	Jav321   string `json:"jav321"`
	AVSOX    string `json:"avsox"`
	MGStage  string `json:"mgstage"`
	DMM      string `json:"dmm"`
	XCity    string `json:"xcity"`
}

type NameRuleConfig struct {
	FolderName  string `json:"folder_name"`
	NamingMedia string `json:"naming_media"`
	NamingFile  string `json:"naming_file"`
}

type UpdateConfig struct {
	UpdateCheck bool `json:"update_check"`
}

type LogConfig struct {
	SaveLog bool `json:"save_log"`
}

type MediaConfig struct {
	MediaType string `json:"media_type"`
	SubType   string `json:"sub_type"`
	MediaPath string `json:"media_path"`
}

func (m MediaConfig) MediaExtensions() map[string]struct{} {
	return splitExts(m.MediaType)
}

func (m MediaConfig) SubtitleExtensions() []string {
	var out []string
	for _, raw := range strings.Split(m.SubType, "|") {
		s := strings.ToLower(strings.TrimSpace(raw))
		if s != "" {
			if !strings.HasPrefix(s, ".") {
				s = "." + s
			}
			out = append(out, s)
		}
	}
	return out
}

func splitExts(raw string) map[string]struct{} {
	res := make(map[string]struct{})
	for _, tok := range strings.Split(raw, "|") {
		s := strings.ToLower(strings.TrimSpace(tok))
		if s == "" {
			continue
		}
		if !strings.HasPrefix(s, ".") {
			s = "." + s
		}
		res[s] = struct{}{}
	}
	return res
}

type EscapeConfig struct {
	Literals string `json:"literals"`
	Folders  string `json:"folders"`
	String   string `json:"string"`
}

type DebugConfig struct {
	Switch bool `json:"switch"`
}

type EmbyConfig struct {
	EmbyURL string `json:"emby_url"`
	APIKey  string `json:"api_key"`
}

type MarkConfig struct {
	PosterMark bool   `json:"poster_mark"`
	ThumbMark  bool   `json:"thumb_mark"`
	MarkSize   int    `json:"mark_size"`
	MarkType   string `json:"mark_type"`
	MarkPos    string `json:"mark_pos"`
}

func (m MarkConfig) EnabledMarks() map[string]struct{} {
	res := make(map[string]struct{})
	for _, tok := range strings.Split(m.MarkType, ",") {
		s := strings.ToUpper(strings.TrimSpace(tok))
		if s != "" {
			res[s] = struct{}{}
		}
	}
	return res
}

type UncensoredConfig struct {
	UncensoredPrefix string `json:"uncensored_prefix"`
	UncensoredPoster int    `json:"uncensored_poster"`
}

type FileDownloadConfig struct {
	NFO    bool `json:"nfo"`
	Poster bool `json:"poster"`
	Fanart bool `json:"fanart"`
	Thumb  bool `json:"thumb"`
}

type ExtraFanartConfig struct {
	ExtraFanartDownload bool   `json:"extrafanart_download"`
	ExtraFanartFolder   string `json:"extrafanart_folder"`
}

// AppConfig mirrors config.ini and the WebUI JSON contract.
type AppConfig struct {
	Common       CommonConfig       `json:"common"`
	Proxy        ProxyConfig        `json:"proxy"`
	HTTP         HTTPConfig         `json:"http"`
	RateLimit    RateLimitConfig    `json:"rate_limit"`
	Cookies      CookiesConfig      `json:"cookies"`
	Domains      DomainsConfig      `json:"domains"`
	NameRule     NameRuleConfig     `json:"name_rule"`
	Update       UpdateConfig       `json:"update"`
	Log          LogConfig          `json:"log"`
	Media        MediaConfig        `json:"media"`
	Escape       EscapeConfig       `json:"escape"`
	DebugMode    DebugConfig        `json:"debug_mode"`
	Emby         EmbyConfig         `json:"emby"`
	Mark         MarkConfig         `json:"mark"`
	Uncensored   UncensoredConfig   `json:"uncensored"`
	FileDownload FileDownloadConfig `json:"file_download"`
	ExtraFanart  ExtraFanartConfig  `json:"extrafanart"`
}

// DefaultConfig returns a complete default AppConfig matching config.ini.
func DefaultConfig() *AppConfig {
	return &AppConfig{
		Common: CommonConfig{
			MainMode:            1,
			FailedOutputFolder:  "failed",
			SuccessOutputFolder: "JAV_output",
			FailedFileMove:      true,
			SoftLink:            false,
			ShowPoster:          true,
			Website:             "all",
		},
		Proxy: ProxyConfig{
			Type:    "system",
			Proxy:   "",
			Timeout: 10,
			Retry:   3,
		},
		HTTP: HTTPConfig{
			Backend:     "native",
			Impersonate: "chrome124",
		},
		RateLimit: RateLimitConfig{
			Default: 0.5,
			JavDB:   3.0,
			JavBus:  1.0,
			Jav321:  0.5,
			DMM:     0.5,
			MGStage: 0.5,
			AVSOX:   1.0,
			XCity:   0.5,
		},
		Cookies: CookiesConfig{
			DMM:     "age_check_done=1",
			MGStage: "adc=1",
		},
		Domains: DomainsConfig{
			JavBus:   "https://www.javbus.com",
			JavBusUS: "https://www.javbus.one",
			JavDB:    "https://javdb.com",
			Jav321:   "https://www.jav321.com",
			AVSOX:    "https://avsox.website",
			MGStage:  "https://www.mgstage.com",
			DMM:      "https://www.dmm.co.jp",
			XCity:    "https://xcity.jp",
		},
		NameRule: NameRuleConfig{
			FolderName:  "actor/number-title-release",
			NamingMedia: "number-title",
			NamingFile:  "number",
		},
		Update: UpdateConfig{UpdateCheck: false},
		Log:    LogConfig{SaveLog: true},
		Media: MediaConfig{
			MediaType: ".mp4|.avi|.rmvb|.wmv|.mov|.mkv|.flv|.ts|.webm",
			SubType:   ".smi|.srt|.idx|.sub|.sup|.psb|.ssa|.ass|.txt|.usf|.xss|.ssf|.rt|.lrc|.sbv|.vtt|.ttml",
			MediaPath: "",
		},
		Escape: EscapeConfig{
			Literals: `\()`,
			Folders:  "failed,JAV_output",
			String:   "1080p,720p,22-sht.me,-HD",
		},
		DebugMode: DebugConfig{Switch: false},
		Emby: EmbyConfig{
			EmbyURL: "http://localhost:8096",
			APIKey:  "",
		},
		Mark: MarkConfig{
			PosterMark: true,
			ThumbMark:  true,
			MarkSize:   3,
			MarkType:   "SUB,LEAK,UNCENSORED",
			MarkPos:    "top_left",
		},
		Uncensored: UncensoredConfig{
			UncensoredPrefix: "S2M|BT|LAF|SMD",
			UncensoredPoster: 0,
		},
		FileDownload: FileDownloadConfig{
			NFO:    true,
			Poster: true,
			Fanart: true,
			Thumb:  true,
		},
		ExtraFanart: ExtraFanartConfig{
			ExtraFanartDownload: false,
			ExtraFanartFolder:   "extrafanart",
		},
	}
}

func parseBool(s string, fallback bool) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}

func parseInt(s string, fallback int) int {
	v, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return fallback
	}
	return v
}

func parseFloat(s string, fallback float64) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return fallback
	}
	return v
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// LoadINI reads config.ini into an AppConfig. If the file does not exist, DefaultConfig is returned.
func LoadINI(path string) (*AppConfig, error) {
	cfg := DefaultConfig()
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return nil, err
	}
	defer f.Close()

	section := ""
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		// Strip UTF-8 BOM if present on first line
		line = strings.TrimPrefix(line, "\ufeff")
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:eq]))
		val := strings.TrimSpace(line[eq+1:])

		switch section {
		case "common":
			switch key {
			case "main_mode":
				cfg.Common.MainMode = parseInt(val, cfg.Common.MainMode)
			case "failed_output_folder":
				cfg.Common.FailedOutputFolder = val
			case "success_output_folder":
				cfg.Common.SuccessOutputFolder = val
			case "failed_file_move":
				cfg.Common.FailedFileMove = parseBool(val, cfg.Common.FailedFileMove)
			case "soft_link":
				cfg.Common.SoftLink = parseBool(val, cfg.Common.SoftLink)
			case "show_poster":
				cfg.Common.ShowPoster = parseBool(val, cfg.Common.ShowPoster)
			case "website":
				cfg.Common.Website = val
			}
		case "proxy":
			switch key {
			case "type":
				cfg.Proxy.Type = val
			case "proxy":
				cfg.Proxy.Proxy = val
			case "timeout":
				cfg.Proxy.Timeout = parseInt(val, cfg.Proxy.Timeout)
			case "retry":
				cfg.Proxy.Retry = parseInt(val, cfg.Proxy.Retry)
			}
		case "http":
			switch key {
			case "backend":
				cfg.HTTP.Backend = val
			case "impersonate":
				cfg.HTTP.Impersonate = val
			}
		case "rate_limit":
			switch key {
			case "default":
				cfg.RateLimit.Default = parseFloat(val, cfg.RateLimit.Default)
			case "javdb":
				cfg.RateLimit.JavDB = parseFloat(val, cfg.RateLimit.JavDB)
			case "javbus":
				cfg.RateLimit.JavBus = parseFloat(val, cfg.RateLimit.JavBus)
			case "jav321":
				cfg.RateLimit.Jav321 = parseFloat(val, cfg.RateLimit.Jav321)
			case "dmm":
				cfg.RateLimit.DMM = parseFloat(val, cfg.RateLimit.DMM)
			case "mgstage":
				cfg.RateLimit.MGStage = parseFloat(val, cfg.RateLimit.MGStage)
			case "avsox":
				cfg.RateLimit.AVSOX = parseFloat(val, cfg.RateLimit.AVSOX)
			case "xcity":
				cfg.RateLimit.XCity = parseFloat(val, cfg.RateLimit.XCity)
			}
		case "cookies":
			switch key {
			case "javbus":
				cfg.Cookies.JavBus = val
			case "javdb":
				cfg.Cookies.JavDB = val
			case "dmm":
				cfg.Cookies.DMM = val
			case "mgstage":
				cfg.Cookies.MGStage = val
			case "jav321":
				cfg.Cookies.Jav321 = val
			case "avsox":
				cfg.Cookies.AVSOX = val
			case "xcity":
				cfg.Cookies.XCity = val
			}
		case "domains":
			switch key {
			case "javbus":
				cfg.Domains.JavBus = val
			case "javbus_us":
				cfg.Domains.JavBusUS = val
			case "javdb":
				cfg.Domains.JavDB = val
			case "jav321":
				cfg.Domains.Jav321 = val
			case "avsox":
				cfg.Domains.AVSOX = val
			case "mgstage":
				cfg.Domains.MGStage = val
			case "dmm":
				cfg.Domains.DMM = val
			case "xcity":
				cfg.Domains.XCity = val
			}
		case "name_rule":
			switch key {
			case "folder_name":
				cfg.NameRule.FolderName = val
			case "naming_media":
				cfg.NameRule.NamingMedia = val
			case "naming_file":
				cfg.NameRule.NamingFile = val
			}
		case "update":
			if key == "update_check" {
				cfg.Update.UpdateCheck = parseBool(val, cfg.Update.UpdateCheck)
			}
		case "log":
			if key == "save_log" {
				cfg.Log.SaveLog = parseBool(val, cfg.Log.SaveLog)
			}
		case "media":
			switch key {
			case "media_type":
				cfg.Media.MediaType = val
			case "sub_type":
				cfg.Media.SubType = val
			case "media_path":
				cfg.Media.MediaPath = val
			}
		case "escape":
			switch key {
			case "literals":
				cfg.Escape.Literals = val
			case "folders":
				cfg.Escape.Folders = val
			case "string":
				cfg.Escape.String = val
			}
		case "debug_mode":
			if key == "switch" {
				cfg.DebugMode.Switch = parseBool(val, cfg.DebugMode.Switch)
			}
		case "emby":
			switch key {
			case "emby_url":
				cfg.Emby.EmbyURL = val
			case "api_key":
				cfg.Emby.APIKey = val
			}
		case "mark":
			switch key {
			case "poster_mark":
				cfg.Mark.PosterMark = parseBool(val, cfg.Mark.PosterMark)
			case "thumb_mark":
				cfg.Mark.ThumbMark = parseBool(val, cfg.Mark.ThumbMark)
			case "mark_size":
				cfg.Mark.MarkSize = parseInt(val, cfg.Mark.MarkSize)
			case "mark_type":
				cfg.Mark.MarkType = val
			case "mark_pos":
				cfg.Mark.MarkPos = val
			}
		case "uncensored":
			switch key {
			case "uncensored_prefix":
				cfg.Uncensored.UncensoredPrefix = val
			case "uncensored_poster":
				cfg.Uncensored.UncensoredPoster = parseInt(val, cfg.Uncensored.UncensoredPoster)
			}
		case "file_download":
			switch key {
			case "nfo":
				cfg.FileDownload.NFO = parseBool(val, cfg.FileDownload.NFO)
			case "poster":
				cfg.FileDownload.Poster = parseBool(val, cfg.FileDownload.Poster)
			case "fanart":
				cfg.FileDownload.Fanart = parseBool(val, cfg.FileDownload.Fanart)
			case "thumb":
				cfg.FileDownload.Thumb = parseBool(val, cfg.FileDownload.Thumb)
			}
		case "extrafanart":
			switch key {
			case "extrafanart_download":
				cfg.ExtraFanart.ExtraFanartDownload = parseBool(val, cfg.ExtraFanart.ExtraFanartDownload)
			case "extrafanart_folder":
				cfg.ExtraFanart.ExtraFanartFolder = val
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// SaveINI writes AppConfig to disk in standard AVDC config.ini format.
func (c *AppConfig) SaveINI(path string) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "[common]\n")
	fmt.Fprintf(&b, "main_mode = %d\n", c.Common.MainMode)
	fmt.Fprintf(&b, "failed_output_folder = %s\n", c.Common.FailedOutputFolder)
	fmt.Fprintf(&b, "success_output_folder = %s\n", c.Common.SuccessOutputFolder)
	fmt.Fprintf(&b, "failed_file_move = %d\n", boolToInt(c.Common.FailedFileMove))
	fmt.Fprintf(&b, "soft_link = %d\n", boolToInt(c.Common.SoftLink))
	fmt.Fprintf(&b, "show_poster = %d\n", boolToInt(c.Common.ShowPoster))
	fmt.Fprintf(&b, "website = %s\n\n", c.Common.Website)

	fmt.Fprintf(&b, "[proxy]\n")
	fmt.Fprintf(&b, "type = %s\n", c.Proxy.Type)
	fmt.Fprintf(&b, "proxy = %s\n", c.Proxy.Proxy)
	fmt.Fprintf(&b, "timeout = %d\n", c.Proxy.Timeout)
	fmt.Fprintf(&b, "retry = %d\n\n", c.Proxy.Retry)

	fmt.Fprintf(&b, "[http]\n")
	fmt.Fprintf(&b, "backend = %s\n", c.HTTP.Backend)
	fmt.Fprintf(&b, "impersonate = %s\n\n", c.HTTP.Impersonate)

	fmt.Fprintf(&b, "[rate_limit]\n")
	fmt.Fprintf(&b, "default = %g\n", c.RateLimit.Default)
	fmt.Fprintf(&b, "javdb = %g\n", c.RateLimit.JavDB)
	fmt.Fprintf(&b, "javbus = %g\n", c.RateLimit.JavBus)
	fmt.Fprintf(&b, "jav321 = %g\n", c.RateLimit.Jav321)
	fmt.Fprintf(&b, "dmm = %g\n", c.RateLimit.DMM)
	fmt.Fprintf(&b, "mgstage = %g\n", c.RateLimit.MGStage)
	fmt.Fprintf(&b, "avsox = %g\n", c.RateLimit.AVSOX)
	fmt.Fprintf(&b, "xcity = %g\n\n", c.RateLimit.XCity)

	fmt.Fprintf(&b, "[cookies]\n")
	fmt.Fprintf(&b, "javbus = %s\n", c.Cookies.JavBus)
	fmt.Fprintf(&b, "javdb = %s\n", c.Cookies.JavDB)
	fmt.Fprintf(&b, "dmm = %s\n", c.Cookies.DMM)
	fmt.Fprintf(&b, "mgstage = %s\n", c.Cookies.MGStage)
	fmt.Fprintf(&b, "jav321 = %s\n", c.Cookies.Jav321)
	fmt.Fprintf(&b, "avsox = %s\n", c.Cookies.AVSOX)
	fmt.Fprintf(&b, "xcity = %s\n\n", c.Cookies.XCity)

	fmt.Fprintf(&b, "[domains]\n")
	fmt.Fprintf(&b, "javbus = %s\n", c.Domains.JavBus)
	fmt.Fprintf(&b, "javbus_us = %s\n", c.Domains.JavBusUS)
	fmt.Fprintf(&b, "javdb = %s\n", c.Domains.JavDB)
	fmt.Fprintf(&b, "jav321 = %s\n", c.Domains.Jav321)
	fmt.Fprintf(&b, "avsox = %s\n", c.Domains.AVSOX)
	fmt.Fprintf(&b, "mgstage = %s\n", c.Domains.MGStage)
	fmt.Fprintf(&b, "dmm = %s\n", c.Domains.DMM)
	fmt.Fprintf(&b, "xcity = %s\n\n", c.Domains.XCity)

	fmt.Fprintf(&b, "[Name_Rule]\n")
	fmt.Fprintf(&b, "folder_name = %s\n", c.NameRule.FolderName)
	fmt.Fprintf(&b, "naming_media = %s\n", c.NameRule.NamingMedia)
	fmt.Fprintf(&b, "naming_file = %s\n\n", c.NameRule.NamingFile)

	fmt.Fprintf(&b, "[update]\n")
	fmt.Fprintf(&b, "update_check = %d\n\n", boolToInt(c.Update.UpdateCheck))

	fmt.Fprintf(&b, "[log]\n")
	fmt.Fprintf(&b, "save_log = %d\n\n", boolToInt(c.Log.SaveLog))

	fmt.Fprintf(&b, "[media]\n")
	fmt.Fprintf(&b, "media_type = %s\n", c.Media.MediaType)
	fmt.Fprintf(&b, "sub_type = %s\n", c.Media.SubType)
	fmt.Fprintf(&b, "media_path = %s\n\n", c.Media.MediaPath)

	fmt.Fprintf(&b, "[escape]\n")
	fmt.Fprintf(&b, "literals = %s\n", c.Escape.Literals)
	fmt.Fprintf(&b, "folders = %s\n", c.Escape.Folders)
	fmt.Fprintf(&b, "string = %s\n\n", c.Escape.String)

	fmt.Fprintf(&b, "[debug_mode]\n")
	fmt.Fprintf(&b, "switch = %d\n\n", boolToInt(c.DebugMode.Switch))

	fmt.Fprintf(&b, "[emby]\n")
	fmt.Fprintf(&b, "emby_url = %s\n", c.Emby.EmbyURL)
	fmt.Fprintf(&b, "api_key = %s\n\n", c.Emby.APIKey)

	fmt.Fprintf(&b, "[mark]\n")
	fmt.Fprintf(&b, "poster_mark = %d\n", boolToInt(c.Mark.PosterMark))
	fmt.Fprintf(&b, "thumb_mark = %d\n", boolToInt(c.Mark.ThumbMark))
	fmt.Fprintf(&b, "mark_size = %d\n", c.Mark.MarkSize)
	fmt.Fprintf(&b, "mark_type = %s\n", c.Mark.MarkType)
	fmt.Fprintf(&b, "mark_pos = %s\n\n", c.Mark.MarkPos)

	fmt.Fprintf(&b, "[uncensored]\n")
	fmt.Fprintf(&b, "uncensored_prefix = %s\n", c.Uncensored.UncensoredPrefix)
	fmt.Fprintf(&b, "uncensored_poster = %d\n\n", c.Uncensored.UncensoredPoster)

	fmt.Fprintf(&b, "[file_download]\n")
	fmt.Fprintf(&b, "nfo = %d\n", boolToInt(c.FileDownload.NFO))
	fmt.Fprintf(&b, "poster = %d\n", boolToInt(c.FileDownload.Poster))
	fmt.Fprintf(&b, "fanart = %d\n", boolToInt(c.FileDownload.Fanart))
	fmt.Fprintf(&b, "thumb = %d\n\n", boolToInt(c.FileDownload.Thumb))

	fmt.Fprintf(&b, "[extrafanart]\n")
	fmt.Fprintf(&b, "extrafanart_download = %d\n", boolToInt(c.ExtraFanart.ExtraFanartDownload))
	fmt.Fprintf(&b, "extrafanart_folder = %s\n", c.ExtraFanart.ExtraFanartFolder)

	return os.WriteFile(path, []byte(b.String()), 0o644)
}

// ResolveConfigPath locates config.ini next to the executable or in the current working directory.
func ResolveConfigPath(explicit string) string {
	if explicit != "" {
		return explicit
	}
	if _, err := os.Stat("config.ini"); err == nil {
		return "config.ini"
	}
	if exe, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(exe), "config.ini")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
		return candidate
	}
	return "config.ini"
}
