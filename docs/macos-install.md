# macOS 使用 osascript 安装哪吒（Nezha）

- 日期：2026-12-19
- 适用产物：`nezha-<version>-arm64.dmg`（Apple 芯片）/ `nezha-<version>-amd64.dmg`（Intel）
- 应用包名：`哪吒.app`（`CFBundleIdentifier: ai.maxwell.nezha`，最低系统版本 macOS 12.0）

## 原理

`osascript` 不直接安装应用，它负责弹出系统管理员授权窗口，并通过 AppleScript 的
`do shell script ... with administrator privileges` 以管理员身份执行一条 shell 命令：
先退出正在运行的哪吒实例，再挂载 DMG、用 `ditto` 复制 `哪吒.app` 到 `/Applications`、
清除隔离属性，最后卸载镜像并启动应用。

## 安装脚本（DMG）

保存为 `install-nezha.sh`，例如 `./install-nezha.sh ~/Downloads/nezha-1.2.0-arm64.dmg`。

```bash
#!/bin/bash
DMG="${1:?用法: $0 <nezha-*.dmg>}"
APP_NAME="哪吒.app"

osascript - "$DMG" "$APP_NAME" <<'EOF'
on run argv
  set dmgPath to item 1 of argv
  set appName to item 2 of argv
  set mountPoint to "/Volumes/nezha-install"
  set dst to "/Applications/" & appName
  set bid to "ai.maxwell.nezha"

  -- 先退出正在运行的实例；应用没在跑时不调用 quit，避免它被拉起。
  if application id bid is running then
    tell application id bid to quit
    repeat 20 times
      delay 0.25
      if not (application id bid is running) then exit repeat
    end repeat
    if application id bid is running then do shell script "killall 哪吒 2>/dev/null || true"
  end if

  set cmd to "mkdir -p " & quoted form of mountPoint & ¬
    " && hdiutil attach " & quoted form of dmgPath & " -nobrowse -readonly -mountpoint " & quoted form of mountPoint & ¬
    " && ditto " & quoted form of (mountPoint & "/" & appName) & " " & quoted form of dst & ¬
    " && (xattr -dr com.apple.quarantine " & quoted form of dst & " || true)" & ¬
    " ; hdiutil detach " & quoted form of mountPoint & " -quiet"

  do shell script cmd with administrator privileges
  do shell script "open " & quoted form of dst
end run
EOF
```

## 直接安装本地构建产物

`bun run build` 后可不经 DMG 安装，在仓库根目录执行：

```bash
osascript - "$PWD/build/darwin-arm64/哪吒.app" <<'EOF'
on run argv
  set src to item 1 of argv
  set dst to "/Applications/哪吒.app"
  set bid to "ai.maxwell.nezha"

  if application id bid is running then
    tell application id bid to quit
    repeat 20 times
      delay 0.25
      if not (application id bid is running) then exit repeat
    end repeat
    if application id bid is running then do shell script "killall 哪吒 2>/dev/null || true"
  end if

  set cp to "ditto " & quoted form of src & " " & quoted form of dst
  set qa to "xattr -dr com.apple.quarantine " & quoted form of dst & " || true"
  do shell script cp & " && (" & qa & ")" with administrator privileges
  do shell script "open " & quoted form of dst
end run
EOF
```

## 不用 osascript 的等价做法

管理员用户通常可以直接写 `/Applications`，不需要授权弹窗：

```bash
killall 哪吒 2>/dev/null
ditto build/darwin-arm64/哪吒.app /Applications/哪吒.app
xattr -dr com.apple.quarantine /Applications/哪吒.app
open /Applications/哪吒.app
```

若提示权限不足，在 `ditto` 与 `xattr` 前加 `sudo`。

## 说明

- **按架构选包**：`uname -m` 为 `arm64` 时用 `nezha-<version>-arm64.dmg`，为 `x86_64` 时用
  `nezha-<version>-amd64.dmg`。CI 产物位于 `build/darwin-arm64/` 与 `build/darwin-amd64/`。
- **先退出运行实例**：按 bundle id `ai.maxwell.nezha` 判断是否在运行，再用 AppleEvent `quit`
  优雅退出并最多等 5 秒，超时用 `killall 哪吒` 兜底。不要直接写 `tell application ... to quit`：
  应用没在运行时该语句会把它启动起来。首次调用 AppleEvent 会弹「终端 想要控制 哪吒」的自动化授权框。
- **两个常见坑**：
  - `do shell script` 里执行的是 `/bin/sh -c`，**工作目录是 `/`**，相对路径（如 `build/darwin-arm64/哪吒.app`）
    会解析到 `/build/...`；一律传绝对路径（上例用 `"$PWD/..."` 由外层 shell 展开）。
  - AppleScript 字符串里**不能换行**；复制命令时要保持一整行，否则换行后的路径会被 `/bin/sh`
    当成新命令执行，报 `is a directory (126)`。
- **隔离属性**：从浏览器下载的 DMG 会给其中的应用带上 `com.apple.quarantine`，未公证或临时签名时
  Gatekeeper 可能拦截，脚本用 `xattr -dr com.apple.quarantine` 清除；`|| true` 让该步骤失败时不中断后续步骤。
- **镜像卸载**：`hdiutil detach` 用 `;` 接在命令末尾，即使复制或清属性失败也会卸载 `/Volumes/nezha-install`。
- **运行环境**：需在图形登录会话的终端中执行，`with administrator privileges` 依赖系统授权弹窗；
  SSH 等无 GUI 会话下会失败。
- **可选提示**：安装成功后如需弹窗提示，可在 AppleScript 末尾追加
  `display dialog "哪吒 已安装" buttons {"好"} default button 1`。
