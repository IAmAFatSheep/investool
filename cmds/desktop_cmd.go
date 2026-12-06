// 桌面客户端模式（内嵌本地服务 + 独立应用窗口 / Electron 后端模式）

package cmds

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/axiaoxin-com/investool/core"
	"github.com/axiaoxin-com/investool/cron"
	"github.com/axiaoxin-com/investool/routes"
	"github.com/axiaoxin-com/investool/services"
	"github.com/axiaoxin-com/investool/webserver"
	"github.com/axiaoxin-com/logging"
	"github.com/urfave/cli/v2"
)

const (
	// ProcessorDesktop 桌面客户端模式
	ProcessorDesktop = "desktop"
)

// FlagsDesktop 桌面客户端命令行参数
func FlagsDesktop() []cli.Flag {
	return []cli.Flag{
		&cli.IntFlag{
			Name:    "port",
			Aliases: []string{"p"},
			Value:   0,
			Usage:   "本地监听端口（默认 0 自动分配空闲端口）",
		},
		&cli.StringFlag{
			Name:    "data-dir",
			Aliases: []string{"d"},
			Value:   "",
			Usage:   "客户端本地数据存储目录（默认 ~/.investool）",
		},
		&cli.StringFlag{
			Name:    "route",
			Aliases: []string{"r"},
			Value:   "/ambush",
			Usage:   "启动后默认打开的页面路径",
		},
		&cli.BoolFlag{
			Name:  "headless-backend",
			Value: false,
			Usage: "仅启动内嵌本地服务供 Electron 桌面壳连接，不自动拉起系统浏览器窗口",
		},
	}
}

// findAppWindowBrowser 查找支持独立应用窗口模式 (--app=) 的本地浏览器内核
func findAppWindowBrowser() string {
	var candidates []string
	switch runtime.GOOS {
	case "darwin":
		candidates = []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
			"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
		}
	case "windows":
		localApp := os.Getenv("LOCALAPPDATA")
		programFiles := os.Getenv("PROGRAMFILES")
		programFilesX86 := os.Getenv("PROGRAMFILES(X86)")
		for _, base := range []string{localApp, programFiles, programFilesX86} {
			if base == "" {
				continue
			}
			candidates = append(candidates,
				filepath.Join(base, "Google", "Chrome", "Application", "chrome.exe"),
				filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe"),
				filepath.Join(base, "Chromium", "Application", "chrome.exe"),
			)
		}
		candidates = append(candidates, "chrome.exe", "msedge.exe")
	default:
		candidates = []string{
			"google-chrome",
			"google-chrome-stable",
			"chromium",
			"chromium-browser",
			"microsoft-edge",
			"microsoft-edge-stable",
			"brave-browser",
		}
	}

	for _, c := range candidates {
		if filepath.IsAbs(c) {
			if st, err := os.Stat(c); err == nil && !st.IsDir() {
				return c
			}
			continue
		}
		if p, err := exec.LookPath(c); err == nil {
			return p
		}
	}
	return ""
}

func launchDesktopWindow(appURL, dataDir string) (*exec.Cmd, bool) {
	browser := findAppWindowBrowser()
	if browser != "" {
		profileDir := filepath.Join(dataDir, "desktop-profile")
		_ = os.MkdirAll(profileDir, 0o755)
		args := []string{
			"--app=" + appURL,
			"--window-size=1380,900",
			"--user-data-dir=" + profileDir,
			"--no-first-run",
			"--no-default-browser-check",
		}
		if runtime.GOOS == "linux" {
			args = append(args, "--class=InvesTool")
		}
		cmd := exec.Command(browser, args...)
		if err := cmd.Start(); err == nil {
			return cmd, true
		}
	}

	// 回退到系统默认方式打开
	var fallback *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		fallback = exec.Command("open", appURL)
	case "windows":
		fallback = exec.Command("rundll32", "url.dll,FileProtocolHandler", appURL)
	default:
		fallback = exec.Command("xdg-open", appURL)
	}
	_ = fallback.Start()
	return nil, false
}

// ActionDesktop 启动桌面客户端模式
func ActionDesktop() func(c *cli.Context) error {
	return func(c *cli.Context) error {
		port := c.Int("port")
		dataDir := strings.TrimSpace(c.String("data-dir"))
		if dataDir == "" {
			dataDir = core.DefaultAmbushDataDir()
		}
		route := strings.TrimSpace(c.String("route"))
		if route == "" {
			route = "/ambush"
		}
		if !strings.HasPrefix(route, "/") {
			route = "/" + route
		}
		headlessBackend := c.Bool("headless-backend")

		listenAddr := fmt.Sprintf("127.0.0.1:%d", port)
		webserver.InitDesktopDefaults(listenAddr, dataDir)

		if err := services.Init(); err != nil {
			logging.Error(nil, "services init error:"+err.Error())
		}

		// 异步启动定时数据同步，避免离线或外部接口延迟阻塞客户端秒开
		go cron.RunCronJobs(true)

		// 启动每日策略定时自动更新引擎（启动补跑 + 交易日盘前/盘后自动刷新）
		dailyMgr := core.GetDailyStrategyManager(dataDir)
		dailyMgr.StartScheduler()
		defer dailyMgr.StopScheduler()

		middlewares := DefaultGinMiddlewares()
		engine := webserver.NewGinEngine(middlewares...)
		routes.Register(engine)

		srv, ln, err := webserver.StartHTTPServer(engine, listenAddr)
		if err != nil {
			return fmt.Errorf("启动桌面本地服务失败: %w", err)
		}
		boundAddr := ln.Addr().String()
		sep := "?"
		if strings.Contains(route, "?") {
			sep = "&"
		}
		appURL := fmt.Sprintf("http://%s%s%sdesktop=1", boundAddr, route, sep)

		// 标准输出协议行，供 Electron 桌面壳精准解析端口与就绪状态
		fmt.Printf("INVESTOOL_DESKTOP_ADDR=%s\n", boundAddr)
		fmt.Printf("INVESTOOL_DESKTOP_URL=%s\n", appURL)
		fmt.Printf("INVESTOOL_DATA_DIR=%s\n", dataDir)

		quit := make(chan os.Signal, 1)
		signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

		var winDone chan error
		if !headlessBackend {
			if winCmd, tracked := launchDesktopWindow(appURL, dataDir); tracked && winCmd != nil {
				winDone = make(chan error, 1)
				go func() {
					winDone <- winCmd.Wait()
				}()
			}
		}

		if winDone != nil {
			select {
			case <-quit:
			case <-winDone:
			}
		} else {
			<-quit
		}

		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
		return nil
	}
}

// CommandDesktop 注册 desktop 子命令
func CommandDesktop() *cli.Command {
	return &cli.Command{
		Name:   ProcessorDesktop,
		Usage:  "以桌面客户端模式启动（零配置自动开窗，支持独立应用窗口与 Electron 壳托管）",
		Flags:  FlagsDesktop(),
		Action: ActionDesktop(),
	}
}
