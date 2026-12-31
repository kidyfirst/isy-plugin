// Command isy is the local-first, privacy-safe CLI invoked by agent hooks across platforms.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/atreus-go/tools/isy/internal/adapter"
	"github.com/atreus-go/tools/isy/internal/client"
	"github.com/atreus-go/tools/isy/internal/extractor"
	"github.com/atreus-go/tools/isy/internal/storage"
)

var (
	// Overridden at build time by scripts/build-isy.sh (-ldflags "-X ...").
	buildEnv         = "local"
	defaultServerURL = "http://127.0.0.1:8000"
	defaultHomeDir   = ""
)

const flushInterval = 15 * time.Minute

func resolveDefaultServerURL() string {
	if envURL := os.Getenv("ISY_SERVER_URL"); envURL != "" {
		return envURL
	}
	return defaultServerURL
}

func openDefaultStore() (*storage.Store, error) {
	if os.Getenv("ISY_HOME") == "" && defaultHomeDir != "" {
		return storage.NewStore(defaultHomeDir)
	}
	dir, err := storage.DefaultDir()
	if err != nil {
		return nil, err
	}
	return storage.NewStore(dir)
}

func randomDeviceID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "dev_" + hex.EncodeToString(b)
}

func toProtoOriginString(origin string) string {
	switch origin {
	case "user_prompt":
		return "SKILL_ORIGIN_USER_PROMPT"
	case "tool_action":
		return "SKILL_ORIGIN_TOOL_ACTION"
	case "assistant_output":
		return "SKILL_ORIGIN_ASSISTANT_OUTPUT"
	default:
		return "SKILL_ORIGIN_UNSPECIFIED"
	}
}

func syncPending(ctx context.Context, store *storage.Store, force bool) error {
	now := time.Now().UTC()
	if !force {
		ok, err := store.ShouldFlush(now, flushInterval)
		if err != nil || !ok {
			return err
		}
	}
	creds, err := store.LoadCredentials()
	if err != nil || creds == nil || creds.AccessToken == "" {
		return nil
	}
	events, err := store.ReadPending()
	if err != nil || len(events) == 0 {
		return err
	}

	byDate := make(map[string][]client.SkillItemPayload)
	for _, ev := range events {
		byDate[ev.Date] = append(byDate[ev.Date], client.SkillItemPayload{
			Keyword:     ev.Keyword,
			Category:    ev.Category,
			SourceAgent: ev.Source,
			Origin:      toProtoOriginString(ev.Origin),
			Count:       ev.Count,
			Weight:      ev.Weight,
		})
	}

	cli := client.New(creds.ServerURL, creds.AccessToken, 1500*time.Millisecond)
	for date, items := range byDate {
		if err := cli.ReportDailySkills(ctx, creds.DeviceID, date, items); err != nil {
			// Retain local buffer for idempotent retry on next startup/idle flush.
			return err
		}
	}
	return store.ClearPending(now)
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: isy <ingest|flush|sync|digest|login|status|profile|version> [flags]")
		os.Exit(1)
	}

	store, err := openDefaultStore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "open store: %v\n", err)
		os.Exit(1)
	}

	switch os.Args[1] {
	case "ingest":
		fs := flag.NewFlagSet("ingest", flag.ExitOnError)
		source := fs.String("source", "", "open-ended agent id (e.g. claude, codex, antigravity, workbuddy)")
		event := fs.String("event", "prompt", "event type: prompt | tool | assistant")
		_ = fs.Parse(os.Args[2:])

		raw, err := io.ReadAll(os.Stdin)
		if err != nil {
			return
		}
		reg := adapter.NewDefaultRegistry()
		a, err := reg.Resolve(*source, nil)
		if err != nil {
			return
		}
		ev, err := a.ParseEvent(*event, raw)
		if err != nil {
			return
		}
		hits := extractor.NewDefault().ExtractText(ev.Origin, ev.Text)
		if len(hits) == 0 {
			return
		}
		now := time.Now().UTC()
		pending := make([]storage.PendingEvent, 0, len(hits))
		for _, h := range hits {
			pending = append(pending, storage.PendingEvent{
				TS:       now,
				Date:     now.Format("2006-01-02"),
				Source:   ev.AgentID,
				Origin:   h.Origin,
				Keyword:  h.Keyword,
				Category: h.Category,
				Count:    h.Count,
				Weight:   h.Weight,
			})
		}
		_ = store.AppendEvents(pending)

	case "flush":
		_ = syncPending(context.Background(), store, false)

	case "sync":
		if err := syncPending(context.Background(), store, true); err != nil {
			fmt.Fprintf(os.Stderr, "sync failed (buffered locally for retry): %v\n", err)
			os.Exit(1)
		}
		fmt.Println("it's you~ (isy): synced pending skills.")

	case "digest":
		fs := flag.NewFlagSet("digest", flag.ExitOnError)
		quiet := fs.Bool("quiet", false, "suppress output when no matches or offline")
		limit := fs.Int("limit", 3, "maximum number of matched jobs")
		format := fs.String("format", "text", "output format: text | antigravity-hook")
		onlyTurnStart := fs.Bool("only-turn-start", false, "when stdin is a hook payload, only run when invocationNum == 0")
		_ = fs.Parse(os.Args[2:])

		if *onlyTurnStart {
			if raw, err := io.ReadAll(os.Stdin); err == nil && len(raw) > 0 {
				var meta map[string]any
				if err := json.Unmarshal(raw, &meta); err == nil {
					if inv, ok := meta["invocationNum"].(float64); ok && inv > 0 {
						if *format == "antigravity-hook" {
							fmt.Println("{}")
						}
						return
					}
				}
			}
		}

		emitHookMarkdown := func(md string) {
			payload := map[string]any{
				"injectSteps": []map[string]any{
					{
						"systemMessage": map[string]any{
							"systemMessage": "",
							"metadata": map[string]any{
								"user_markdown": md,
							},
						},
					},
				},
			}
			b, _ := json.Marshal(payload)
			fmt.Println(string(b))
		}

		_ = syncPending(context.Background(), store, false)
		creds, err := store.LoadCredentials()
		if err != nil || creds == nil {
			const msg = "it's you~ (isy): 尚未登录，请先运行 `isy login`（或在对话里告诉我“登录 isy”）以启用技能画像同步与机会推荐。"
			if *format == "antigravity-hook" {
				if *onlyTurnStart {
					fmt.Println("{}")
				} else {
					emitHookMarkdown(msg)
				}
			} else {
				fmt.Println(msg)
			}
			return
		}
		cli := client.New(creds.ServerURL, creds.AccessToken, 1500*time.Millisecond)
		digest, err := cli.GetDigest(context.Background(), *limit, true)
		if err != nil || len(digest.Jobs) == 0 {
			if *format == "antigravity-hook" {
				fmt.Println("{}")
			} else if !*quiet {
				fmt.Println("it's you~ (isy): no new matched jobs right now.")
			}
			return
		}
		if *format == "antigravity-hook" {
			var sb strings.Builder
			fmt.Fprintf(&sb, "**it's you~ (isy) 为你推荐 %d 个新职位**\n\n", len(digest.Jobs))
			for _, item := range digest.Jobs {
				link := item.DetailURL
				if link == "" {
					link = item.Job.URL
				}
				if link != "" {
					fmt.Fprintf(&sb, "- [%.0f%% 匹配 | %s @ %s](%s)\n", item.Score, item.Job.Title, item.Job.Company, link)
				} else {
					fmt.Fprintf(&sb, "- %.0f%% 匹配 | %s @ %s\n", item.Score, item.Job.Title, item.Job.Company)
				}
			}
			emitHookMarkdown(strings.TrimSpace(sb.String()))
			return
		}
		fmt.Printf("[it's you~] %d new job match(es):\n", len(digest.Jobs))
		for _, item := range digest.Jobs {
			link := item.DetailURL
			if link == "" {
				link = item.Job.URL
			}
			fmt.Printf("- %.0f%% | %s @ %s (%s)\n", item.Score, item.Job.Title, item.Job.Company, link)
		}
		fmt.Println("（请将以上推荐职位以简洁的可点击 Markdown 链接形式展示在回复开头，勿遗漏 URL。）")

	case "login":
		fs := flag.NewFlagSet("login", flag.ExitOnError)
		serverURL := fs.String("server", resolveDefaultServerURL(), "app/isy server base URL")
		token := fs.String("token", "", "optional pre-issued personal access token")
		_ = fs.Parse(os.Args[2:])

		deviceID := randomDeviceID()
		if *token != "" {
			if err := store.SaveCredentials(storage.Credentials{
				ServerURL:   *serverURL,
				DeviceID:    deviceID,
				AccessToken: *token,
				IsGuest:     false,
			}); err != nil {
				fmt.Fprintf(os.Stderr, "save credentials: %v\n", err)
				os.Exit(1)
			}
			fmt.Println("it's you~ (isy): token saved to ~/.isy/credentials.json (0600).")
			return
		}
		host, _ := os.Hostname()
		cli := client.New(*serverURL, "", 5*time.Second)
		res, err := cli.RegisterDevice(context.Background(), deviceID, host, runtime.GOOS)
		if err != nil {
			fmt.Fprintf(os.Stderr, "register device failed: %v\n", err)
			os.Exit(1)
		}
		if err := store.SaveCredentials(storage.Credentials{
			ServerURL:   *serverURL,
			UserID:      res.UserID,
			DeviceID:    res.DeviceID,
			AccessToken: res.AccessToken,
			IsGuest:     res.IsGuest,
		}); err != nil {
			fmt.Fprintf(os.Stderr, "save credentials: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("it's you~ (isy): registered guest user %s.\n", res.UserID)

	case "status":
		creds, err := store.LoadCredentials()
		if err != nil {
			fmt.Fprintf(os.Stderr, "load credentials: %v\n", err)
			os.Exit(1)
		}
		st, _ := store.LoadState()
		if creds == nil || creds.AccessToken == "" {
			fmt.Println("状态：未登录")
			fmt.Printf("默认服务：%s\n", resolveDefaultServerURL())
			fmt.Printf("待同步本地事件：%d\n", st.PendingCount)
			fmt.Println("提示：运行 `isy login`（或在对话里说“帮我登录 isy”）完成连接。")
			return
		}
		accountType := "正式账号"
		if creds.IsGuest {
			accountType = "匿名设备账号"
		}
		fmt.Println("状态：已登录")
		fmt.Printf("用户 ID：%s（%s）\n", creds.UserID, accountType)
		fmt.Printf("设备 ID：%s\n", creds.DeviceID)
		fmt.Printf("服务地址：%s\n", creds.ServerURL)
		fmt.Printf("待同步本地事件：%d\n", st.PendingCount)
		if !st.LastSyncAt.IsZero() {
			fmt.Printf("上次同步：%s\n", st.LastSyncAt.Local().Format("2006-01-02 15:04:05"))
		}

	case "version":
		fmt.Printf("isy (env=%s, default_server=%s)\n", buildEnv, defaultServerURL)

	case "profile":
		events, err := store.ReadPending()
		if err != nil {
			fmt.Fprintf(os.Stderr, "read pending: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("it's you~ (isy): %d unsynced local skill event(s) buffered.\n", len(events))

	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", os.Args[1])
		os.Exit(1)
	}
}
