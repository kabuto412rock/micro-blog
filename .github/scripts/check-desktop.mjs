// 在 Windows 啟動桌面版，以 WebView2 的偵錯連接埠操作畫面。只供 CI 使用。
// 用法：node check-desktop.mjs <exe> <截圖資料夾>
import assert from "node:assert/strict";
import { execFileSync, spawn } from "node:child_process";
import { mkdirSync, mkdtempSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { basename, join, resolve } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";

if (process.env.CI !== "true") throw new Error("This script only runs in CI");

const [exe, screenshots] = process.argv.slice(2).map((path) => resolve(path));
const port = 9333;
const env = {
  ...process.env,
  MICROBLOG_DATA_DIR: mkdtempSync(join(tmpdir(), "microblog-")),
};
// Wails 會清除 WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS，因此改用登錄檔開啟偵錯連接埠
// 測試機以系統管理員執行，此時 WebView2 可能只讀取 HKLM
for (const root of ["HKLM", "HKCU"]) {
  execFileSync("reg", ["add", `${root}\\Software\\Policies\\Microsoft\\Edge\\WebView2\\AdditionalBrowserArguments`,
    "/v", basename(exe), "/t", "REG_SZ", "/d", `--remote-debugging-port=${port}`, "/f"]);
}
mkdirSync(screenshots, { recursive: true });

async function until(label, check, seconds = 30) {
  const end = Date.now() + seconds * 1000;
  let last;
  while (Date.now() < end) {
    try {
      if ((last = await check())) return last;
    } catch (error) {
      last = error;
    }
    await sleep(100);
  }
  throw new Error(`${label}: timed out (${last})`);
}

// 連不上畫面時，記下瀏覽器參數和整個桌面
function describeDesktop() {
  const script = `
    Get-CimInstance Win32_Process -Filter "Name='msedgewebview2.exe' OR Name='${basename(exe)}'" | ForEach-Object { $_.CommandLine }
    Add-Type -AssemblyName System.Windows.Forms, System.Drawing
    $area = [System.Windows.Forms.SystemInformation]::VirtualScreen
    $image = New-Object System.Drawing.Bitmap $area.Width, $area.Height
    [System.Drawing.Graphics]::FromImage($image).CopyFromScreen($area.Location, [System.Drawing.Point]::Empty, $area.Size)
    $image.Save("${join(screenshots, "desktop.png")}")`;
  execFileSync("powershell", ["-NoProfile", "-Command", script], { stdio: "inherit" });
}

async function start() {
  const child = spawn(exe, { env, stdio: "inherit" });
  const exited = new Promise((done) => child.once("exit", done));
  const target = await until("window", async () =>
    (await (await fetch(`http://127.0.0.1:${port}/json`)).json()).find((item) => item.type === "page" && item.url.includes("wails")))
    .catch((error) => { describeDesktop(); child.kill(); throw error; });
  const socket = new WebSocket(target.webSocketDebuggerUrl);
  await new Promise((done, failed) => { socket.onopen = done; socket.onerror = failed; });
  const pending = new Map();
  const problems = [];
  let next = 0;
  socket.onmessage = ({ data }) => {
    const message = JSON.parse(data);
    if (message.id) {
      pending.get(message.id)?.(message);
      pending.delete(message.id);
    } else if (message.method === "Runtime.exceptionThrown") {
      problems.push(JSON.stringify(message.params));
    } else if (message.method === "Log.entryAdded" && message.params.entry.level === "error") {
      problems.push(message.params.entry.text);
    }
  };
  const send = async (method, params = {}) => {
    const id = ++next;
    const answer = new Promise((done) => pending.set(id, done));
    socket.send(JSON.stringify({ id, method, params }));
    const message = await answer;
    if (message.error) throw new Error(`${method}: ${message.error.message}`);
    return message.result;
  };
  const run = async (expression) => {
    const { result, exceptionDetails } = await send("Runtime.evaluate", { expression, awaitPromise: true, returnByValue: true });
    if (exceptionDetails) throw new Error(exceptionDetails.exception?.description ?? exceptionDetails.text);
    return result.value;
  };
  await send("Runtime.enable");
  await send("Log.enable");
  await until("first screen", () => run(`!!document.querySelector("#note-content, [role=alert]")`));
  return {
    child, exited, problems, run,
    text: (selector) => run(`document.querySelector(${JSON.stringify(selector)})?.innerText ?? ""`),
    click: (selector) => run(`document.querySelector(${JSON.stringify(selector)}).click()`),
    async type(selector, text) {
      await run(`{ const e = document.querySelector(${JSON.stringify(selector)}); e.focus(); e.select(); }`);
      await send("Input.insertText", { text });
    },
    async screenshot(name) {
      const { data } = await send("Page.captureScreenshot", { format: "png" });
      writeFileSync(join(screenshots, `${name}.png`), Buffer.from(data, "base64"));
    },
    async close() {
      execFileSync("powershell", ["-NoProfile", "-Command", `if (-not (Get-Process -Id ${child.pid}).CloseMainWindow()) { exit 1 }`]);
      assert.equal(await Promise.race([exited, sleep(15000, "still running", { ref: false })]), 0, "exit after closing the window");
    },
  };
}

const ok = (label) => console.log(`ok: ${label}`);
const saved = (app) => until("saved", async () => (await app.text(".save-state")).includes("已儲存"));
const items = (app) => app.run(`document.querySelectorAll(".note-item").length`);

let app = await start();
try {
  await app.screenshot("1-empty");
  assert.equal(await app.run("document.activeElement.id"), "note-content");
  ok("ready to write after opening");

  await app.type("#note-content", "# 今天\n\n學了 **Go** 和 [Wails](https://wails.io)。\n\n- [x] 第一版\n- [ ] 第二版\n\n<img src=x onerror=alert(1)>");
  await app.type("#note-title", "桌面版的第一篇");
  await saved(app);
  await until("preview", () => app.run(`!!document.querySelector(".article-prose h1, .article-prose strong")`));
  assert.equal(await app.run(`document.querySelectorAll(".article-prose img").length`), 0);
  assert.equal(await items(app), 1);
  ok("autosave, preview and HTML shown as text");

  await app.click(".sidebar-top .button");
  await until("blank note", () => app.run(`document.querySelector("#note-content").value === ""`));
  await app.type("#note-content", "買牛奶");
  await saved(app);
  await until("two notes", async () => (await items(app)) === 2);
  await app.type(".search", "wails");
  await until("search", async () => (await items(app)) === 1);
  await app.click(".note-item");
  await until("open note", () => app.run(`document.querySelector("#note-title").value === "桌面版的第一篇"`));
  await app.run(`{ const e = document.querySelector(".search"); e.value = ""; e.dispatchEvent(new Event("input")); }`);
  await until("full list", async () => (await items(app)) === 2);
  await until("preview of opened note", () => app.run(`!!document.querySelector(".article-prose h1")`));
  ok("new note, search and open");
  await app.screenshot("2-notes");

  // 打字後立刻關閉視窗，最後的內容也要保留
  await app.type("#note-title", "關閉前的修改");
  await app.close();
  assert.deepEqual(app.problems, []);
  app = await start();
  await until("notes after reopening", async () => (await items(app)) === 2);
  await until("last change", async () => (await app.text(".note-list")).includes("關閉前的修改"));
  ok("last change is kept when closing at once");

  await app.click(".note-item");
  await until("delete button", () => app.run(`!!document.querySelector(".editor-footer .danger")`));
  await app.click(".editor-footer .danger");
  await app.screenshot("3-delete");
  await app.click(".danger-solid");
  await until("one note left", async () => (await items(app)) === 1);
  assert.match(await app.text(".note-list"), /買牛奶/);
  ok("delete");

  await app.close();
  assert.deepEqual(app.problems, []);
  console.log("All desktop checks passed");
} catch (error) {
  console.error("Page problems:", app.problems);
  await app.screenshot("failure").catch(() => {});
  app.child.kill();
  throw error;
}
process.exit(0);
