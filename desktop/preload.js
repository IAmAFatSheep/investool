const { contextBridge, ipcRenderer } = require("electron");

contextBridge.exposeInMainWorld("investoolDesktop", {
  platform: process.platform,
  openDataDir: () => ipcRenderer.invoke("desktop:open-data-dir"),
  onSwitchTab: (callback) => {
    if (typeof callback !== "function") return;
    ipcRenderer.on("desktop:switch-tab", (_event, tabId) => {
      callback(tabId);
    });
  },
  onRefreshDaily: (callback) => {
    if (typeof callback !== "function") return;
    ipcRenderer.on("desktop:refresh-daily", () => {
      callback();
    });
  },
});
