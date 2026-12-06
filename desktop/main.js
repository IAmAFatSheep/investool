const { app, BrowserWindow, Menu, shell, ipcMain, dialog } = require("electron");
const { spawn } = require("child_process");
const fs = require("fs");
const http = require("http");
const path = require("path");

let mainWindow = null;
let splashWindow = null;
let backendProc = null;
let backendBaseUrl = "";
let backendDataDir = "";

function getDataDir() {
  return path.join(app.getPath("userData"), "investool-data");
}

function getBoundsPath() {
  return path.join(app.getPath("userData"), "window-bounds.json");
}

function loadWindowBounds() {
  try {
    const raw = fs.readFileSync(getBoundsPath(), "utf8");
    const b = JSON.parse(raw);
    if (b && b.width >= 960 && b.height >= 640) {
      return b;
    }
  } catch (_) {}
  return { width: 1380, height: 900 };
}

function saveWindowBounds(win) {
  if (!win || win.isDestroyed() || win.isMinimized() || win.isMaximized()) return;
  try {
    fs.writeFileSync(getBoundsPath(), JSON.stringify(win.getBounds()), "utf8");
  } catch (_) {}
}

function resolveIconPath() {
  const candidates = [
    path.join(process.resourcesPath || "", "icon.png"),
    path.resolve(__dirname, "..", "statics", "img", "sidenav_icon.png"),
  ];
  return candidates.find((p) => p && fs.existsSync(p));
}

function resolveBackendBinary() {
  const binName = process.platform === "win32" ? "investool.exe" : "investool";
  const candidates = [
    path.join(process.resourcesPath || "", "bin", binName),
    path.join(__dirname, "resources", "bin", binName),
    path.resolve(__dirname, "..", binName),
    "/tmp/investool",
  ];
  for (const p of candidates) {
    if (p && fs.existsSync(p)) {
      return p;
    }
  }
  return "";
}

function checkPing(baseUrl) {
  return new Promise((resolve) => {
    const req = http.get(`${baseUrl}/x/ping`, { timeout: 1500 }, (res) => {
      res.resume();
      resolve(res.statusCode >= 200 && res.statusCode < 500);
    });
    req.on("error", () => resolve(false));
    req.on("timeout", () => {
      req.destroy();
      resolve(false);
    });
  });
}

async function waitForBackendReady(baseUrl, timeoutMs = 15000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    if (await checkPing(baseUrl)) {
      return true;
    }
    await new Promise((r) => setTimeout(r, 150));
  }
  return false;
}

function startBackend() {
  return new Promise((resolve, reject) => {
    const bin = resolveBackendBinary();
    if (!bin) {
      reject(new Error("未找到 investool 后端二进制文件，请先执行 npm run build:backend"));
      return;
    }

    backendDataDir = getDataDir();
    fs.mkdirSync(backendDataDir, { recursive: true });

    const args = [
      "desktop",
      "--headless-backend",
      "--port",
      "0",
      "--data-dir",
      backendDataDir,
      "--route",
      "/ambush",
    ];

    backendProc = spawn(bin, args, {
      stdio: ["ignore", "pipe", "pipe"],
      windowsHide: true,
    });

    let settled = false;
    let stderrBuf = "";
    const timer = setTimeout(() => {
      if (!settled) {
        settled = true;
        reject(new Error(`后端启动超时。错误日志：${stderrBuf.slice(-400)}`));
      }
    }, 15000);

    backendProc.stdout.on("data", async (chunk) => {
      const text = chunk.toString("utf8");
      const lines = text.split(/\r?\n/);
      for (const line of lines) {
        if (line.startsWith("INVESTOOL_DESKTOP_ADDR=")) {
          const addr = line.slice("INVESTOOL_DESKTOP_ADDR=".length).trim();
          backendBaseUrl = `http://${addr}`;
        }
        if (line.startsWith("INVESTOOL_DESKTOP_URL=") && !settled) {
          const appUrl = line.slice("INVESTOOL_DESKTOP_URL=".length).trim();
          const u = new URL(appUrl);
          backendBaseUrl = `${u.protocol}//${u.host}`;
          const ok = await waitForBackendReady(backendBaseUrl);
          if (!settled) {
            settled = true;
            clearTimeout(timer);
            if (ok) {
              resolve({ baseUrl: backendBaseUrl, appUrl });
            } else {
              reject(new Error("后端端口已绑定但健康检查未通过"));
            }
          }
        }
      }
    });

    backendProc.stderr.on("data", (chunk) => {
      stderrBuf += chunk.toString("utf8");
    });

    backendProc.on("error", (err) => {
      if (!settled) {
        settled = true;
        clearTimeout(timer);
        reject(err);
      }
    });

    backendProc.on("exit", (code) => {
      if (!settled) {
        settled = true;
        clearTimeout(timer);
        reject(new Error(`后端进程提前退出 (code=${code})：${stderrBuf.slice(-400)}`));
      }
      backendProc = null;
    });
  });
}

function stopBackend() {
  if (!backendProc) return;
  try {
    backendProc.kill("SIGTERM");
  } catch (_) {}
  backendProc = null;
}

function buildMenu() {
  const sendTab = (tabId) => {
    if (!mainWindow || mainWindow.isDestroyed()) return;
    const url = mainWindow.webContents.getURL();
    if (!url.includes("/ambush")) {
      mainWindow.loadURL(`${backendBaseUrl}/ambush?desktop=1`).then(() => {
        mainWindow.webContents.send("desktop:switch-tab", tabId);
      });
    } else {
      mainWindow.webContents.send("desktop:switch-tab", tabId);
    }
  };

  const triggerRefresh = () => {
    if (!mainWindow || mainWindow.isDestroyed()) return;
    sendTab("tab_daily");
    mainWindow.webContents.send("desktop:refresh-daily");
  };

  const template = [
    {
      label: "工作台",
      submenu: [
        { label: "立即更新今日策略", accelerator: "CmdOrCtrl+U", click: triggerRefresh },
        { type: "separator" },
        { label: "1. 今日每日策略", accelerator: "CmdOrCtrl+1", click: () => sendTab("tab_daily") },
        { label: "2. 个股埋伏诊断", accelerator: "CmdOrCtrl+2", click: () => sendTab("tab_diagnose") },
        { label: "3. 批量埋伏选股", accelerator: "CmdOrCtrl+3", click: () => sendTab("tab_screener") },
        { label: "4. 埋伏池与催化日历", accelerator: "CmdOrCtrl+4", click: () => sendTab("tab_watchlist") },
        { label: "5. 3-4-3 仓位与风控计算器", accelerator: "CmdOrCtrl+5", click: () => sendTab("tab_calculator") },
        { label: "6. SOP 与月度复盘", accelerator: "CmdOrCtrl+6", click: () => sendTab("tab_sop") },
        { type: "separator" },
        {
          label: "打开本地数据目录",
          click: () => {
            if (backendDataDir) shell.openPath(backendDataDir);
          },
        },
        { type: "separator" },
        { role: "quit", label: "退出客户端" },
      ],
    },
    {
      label: "页面切换",
      submenu: [
        {
          label: "低位埋伏工作台",
          click: () => mainWindow && mainWindow.loadURL(`${backendBaseUrl}/ambush?desktop=1`),
        },
        {
          label: "股票基本面筛选",
          click: () => mainWindow && mainWindow.loadURL(`${backendBaseUrl}/?desktop=1`),
        },
        {
          label: "基金 4433 筛选",
          click: () => mainWindow && mainWindow.loadURL(`${backendBaseUrl}/fund?desktop=1`),
        },
      ],
    },
    {
      label: "视图",
      submenu: [
        { role: "reload", label: "重新加载" },
        { role: "forceReload", label: "强制刷新" },
        { type: "separator" },
        { role: "resetZoom", label: "实际大小" },
        { role: "zoomIn", label: "放大" },
        { role: "zoomOut", label: "缩小" },
        { type: "separator" },
        { role: "togglefullscreen", label: "切换全屏" },
        { role: "toggleDevTools", label: "开发者工具" },
      ],
    },
    {
      label: "帮助",
      submenu: [
        {
          label: "关于 InvesTool 桌面客户端",
          click: () => {
            dialog.showMessageBox(mainWindow, {
              type: "info",
              title: "关于 InvesTool 桌面客户端",
              message: "InvesTool A股低位埋伏策略客户端",
              detail: `版本：${app.getVersion()}\n本地引擎：${backendBaseUrl}\n数据目录：${backendDataDir}\n\n本工具仅供策略研究与仓位管理辅助，不构成任何投资建议。`,
            });
          },
        },
      ],
    },
  ];
  Menu.setApplicationMenu(Menu.buildFromTemplate(template));
}

function createSplashWindow() {
  splashWindow = new BrowserWindow({
    width: 460,
    height: 270,
    frame: false,
    resizable: false,
    center: true,
    backgroundColor: "#0f172a",
    icon: resolveIconPath(),
    webPreferences: {
      contextIsolation: true,
      nodeIntegration: false,
    },
  });
  splashWindow.loadFile(path.join(__dirname, "splash.html"));
}

function createMainWindow(appUrl) {
  const bounds = loadWindowBounds();
  mainWindow = new BrowserWindow({
    width: bounds.width,
    height: bounds.height,
    x: bounds.x,
    y: bounds.y,
    minWidth: 1080,
    minHeight: 720,
    show: false,
    title: "InvesTool - A股低位埋伏策略客户端",
    backgroundColor: "#f4f6f9",
    icon: resolveIconPath(),
    webPreferences: {
      preload: path.join(__dirname, "preload.js"),
      contextIsolation: true,
      nodeIntegration: false,
    },
  });

  mainWindow.webContents.setWindowOpenHandler(({ url }) => {
    if (url.startsWith("http://") || url.startsWith("https://")) {
      if (!url.startsWith(backendBaseUrl)) {
        shell.openExternal(url);
        return { action: "deny" };
      }
    }
    return { action: "allow" };
  });

  mainWindow.on("resize", () => saveWindowBounds(mainWindow));
  mainWindow.on("move", () => saveWindowBounds(mainWindow));
  mainWindow.on("closed", () => {
    mainWindow = null;
  });

  mainWindow.once("ready-to-show", () => {
    if (splashWindow && !splashWindow.isDestroyed()) {
      splashWindow.close();
      splashWindow = null;
    }
    mainWindow.show();
    mainWindow.focus();
  });

  mainWindow.loadURL(appUrl);
}

ipcMain.handle("desktop:open-data-dir", async () => {
  if (backendDataDir) {
    return shell.openPath(backendDataDir);
  }
  return "";
});

const gotLock = app.requestSingleInstanceLock();
if (!gotLock) {
  app.quit();
} else {
  app.on("second-instance", () => {
    if (mainWindow) {
      if (mainWindow.isMinimized()) mainWindow.restore();
      mainWindow.focus();
    }
  });

  app.whenReady().then(async () => {
    createSplashWindow();
    try {
      const { appUrl } = await startBackend();
      buildMenu();
      createMainWindow(appUrl);
    } catch (err) {
      if (splashWindow && !splashWindow.isDestroyed()) {
        splashWindow.close();
        splashWindow = null;
      }
      dialog.showErrorBox("InvesTool 启动失败", err && err.message ? err.message : String(err));
      app.quit();
    }
  });

  app.on("window-all-closed", () => {
    stopBackend();
    app.quit();
  });

  app.on("before-quit", () => {
    stopBackend();
  });
}
