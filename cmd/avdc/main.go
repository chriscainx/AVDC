package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"time"

	"github.com/chriscainx/AVDC/internal/config"
	"github.com/chriscainx/AVDC/internal/httpclient"
	"github.com/chriscainx/AVDC/internal/media"
	"github.com/chriscainx/AVDC/internal/parser"
	"github.com/chriscainx/AVDC/internal/pipeline"
	"github.com/chriscainx/AVDC/internal/scraper"
	"github.com/chriscainx/AVDC/internal/webui"
)

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

func runWeb(args []string, autoOpen bool) int {
	fs := flag.NewFlagSet("web", flag.ExitOnError)
	host := fs.String("host", "127.0.0.1", "Bind host address")
	port := fs.Int("port", 8080, "Preferred port")
	cfgPath := fs.String("config", "", "Path to config.ini")
	noBrowser := fs.Bool("no-browser", !autoOpen, "Do not automatically open browser")
	_ = fs.Parse(args)

	resolvedCfg := config.ResolveConfigPath(*cfgPath)
	webui.EnsureDefaultConfig(resolvedCfg)

	ln, actualPort, err := webui.ListenAvailable(*host, *port)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to start WebUI: %v\n", err)
		return 1
	}

	url := fmt.Sprintf("http://%s:%d", *host, actualPort)
	fmt.Printf("AVDC v%s (Go) WebUI listening on %s\n", config.Version, url)
	fmt.Printf("Config: %s\n", resolvedCfg)
	fmt.Println("Press Ctrl+C to stop.")

	if !*noBrowser {
		go func() {
			time.Sleep(400 * time.Millisecond)
			openBrowser(url)
		}()
	}

	state := webui.NewState(resolvedCfg)
	server := &http.Server{Handler: webui.NewHandler(state)}
	if err := server.Serve(ln); err != nil && err != http.ErrServerClosed {
		fmt.Fprintf(os.Stderr, "Server error: %v\n", err)
		return 1
	}
	return 0
}

func runBatch(args []string) int {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	mediaPath := fs.String("path", "", "Directory containing videos")
	site := fs.String("site", "", "Override scraper site (all, javbus, javdb, jav321, dmm, mgstage, avsox, xcity)")
	cfgPath := fs.String("config", "", "Path to config.ini")
	_ = fs.Parse(args)

	cfg, err := config.LoadINI(config.ResolveConfigPath(*cfgPath))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Config error: %v\n", err)
		return 1
	}
	pipe, err := pipeline.New(cfg, nil, "", pipeline.Callbacks{
		OnLog: func(msg string) { fmt.Println(msg) },
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Init error: %v\n", err)
		return 1
	}
	results := pipe.ProcessDirectory(*mediaPath, *site)
	okCount := 0
	for _, r := range results {
		if r.Status == "success" {
			okCount++
		}
	}
	fmt.Printf("[*] Done: %d/%d succeeded.\n", okCount, len(results))
	return 0
}

func runParse(args []string) int {
	fs := flag.NewFlagSet("parse", flag.ExitOnError)
	cfgPath := fs.String("config", "", "Path to config.ini")
	_ = fs.Parse(args)
	if fs.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "Usage: avdc parse [--config config.ini] <file_or_dir>")
		return 2
	}
	cfg, err := config.LoadINI(config.ResolveConfigPath(*cfgPath))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Config error: %v\n", err)
		return 1
	}
	target := fs.Arg(0)
	var files []string
	if st, err := os.Stat(target); err == nil && !st.IsDir() {
		files = []string{target}
	} else {
		files = parser.DiscoverMovies(target, cfg.Media.MediaExtensions(), cfg.Escape.Folders)
	}
	for _, f := range files {
		info := parser.ParseMediaFile(f, cfg)
		fmt.Printf("%s -> %s (part=%q sub=%v leak=%v uncensored=%v)\n",
			info.Filename, info.Number, info.Part, info.HasCNSub, info.IsLeak, info.IsUncensored)
	}
	return 0
}

func runScrape(args []string) int {
	fs := flag.NewFlagSet("scrape", flag.ExitOnError)
	site := fs.String("site", "all", "Scraper site")
	appointURL := fs.String("url", "", "Direct detail page URL")
	cfgPath := fs.String("config", "", "Path to config.ini")
	_ = fs.Parse(args)
	if fs.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "Usage: avdc scrape [--site all] [--url URL] <NUMBER>")
		return 2
	}
	cfg, err := config.LoadINI(config.ResolveConfigPath(*cfgPath))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Config error: %v\n", err)
		return 1
	}
	client, err := httpclient.NewFromConfig(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "HTTP client error: %v\n", err)
		return 1
	}
	router := scraper.NewRouter(client, cfg)
	meta := router.Scrape(fs.Arg(0), *site, *appointURL)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(meta)
	if !meta.IsValid() {
		return 1
	}
	return 0
}

func runEmbySync(args []string) int {
	fs := flag.NewFlagSet("emby-sync", flag.ExitOnError)
	dir := fs.String("dir", "Actor", "Local actor portrait directory")
	apply := fs.Bool("apply", false, "Upload matched actor avatars (default is dry-run)")
	cfgPath := fs.String("config", "", "Path to config.ini")
	_ = fs.Parse(args)

	cfg, err := config.LoadINI(config.ResolveConfigPath(*cfgPath))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Config error: %v\n", err)
		return 1
	}
	client, err := httpclient.NewFromConfig(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "HTTP client error: %v\n", err)
		return 1
	}
	emby := media.NewEmbyClient(cfg.Emby, client)
	matched, err := emby.SyncActorFolder(*dir, !*apply)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Emby sync error: %v\n", err)
		return 1
	}
	for _, m := range matched {
		fmt.Printf("%s <- %s\n", m.Actor, m.File)
	}
	fmt.Printf("[*] Total matched: %d (dry_run=%v)\n", len(matched), !*apply)
	return 0
}

func printUsage() {
	fmt.Printf("AVDC v%s (Go Standalone Edition)\n\n", config.Version)
	fmt.Println("Usage:")
	fmt.Println("  avdc                     Start WebUI and automatically open browser")
	fmt.Println("  avdc web [flags]         Start local WebUI server (--host, --port, --no-browser, --config)")
	fmt.Println("  avdc run [flags]         Batch scrape & organize videos (--path, --site, --config)")
	fmt.Println("  avdc parse <path>        Preview extracted movie numbers without scraping")
	fmt.Println("  avdc scrape <number>     Query metadata for a single number and print JSON")
	fmt.Println("  avdc emby-sync [flags]   Sync local actor portraits to Emby/Jellyfin (--dir, --apply)")
	fmt.Println("  avdc --version           Print version")
}

func main() {
	if len(os.Args) <= 1 {
		os.Exit(runWeb(nil, true))
	}

	switch os.Args[1] {
	case "-v", "--version", "version":
		fmt.Printf("AVDC %s\n", config.Version)
		return
	case "-h", "--help", "help":
		printUsage()
		return
	case "web":
		os.Exit(runWeb(os.Args[2:], true))
	case "run":
		os.Exit(runBatch(os.Args[2:]))
	case "parse":
		os.Exit(runParse(os.Args[2:]))
	case "scrape":
		os.Exit(runScrape(os.Args[2:]))
	case "emby-sync":
		os.Exit(runEmbySync(os.Args[2:]))
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n\n", os.Args[1])
		printUsage()
		os.Exit(2)
	}
}
