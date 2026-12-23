# QuotaLume

轻量自托管的 Codex 与 Gemini 额度面板。一个 Go 可执行文件，内嵌中文界面，无前端构建步骤、外部字体或数据库服务依赖。真实模式面向 Linux。

![使用虚构数据的总览](preview.png)

[登录页面](login.png) · [空账号总览](empty.png) · [手机布局](mobile.png) · [下载发行版](https://github.com/Richard2091/QuotaLume/releases)

## 先试用

下载对应平台的文件。Linux 下执行以下命令，Windows 使用 `quotalume-windows-amd64.exe -demo`。

```sh
chmod +x quotalume-linux-amd64
./quotalume-linux-amd64 -demo
```

打开 [本机面板](http://127.0.0.1:8787)。演示模式只用内存中的虚构数据，不读取真实配置、不发信、不运行模型，重启还原。

## 日常使用

- 账号表并排展示 5 小时和每周剩余比例、距重置时间。点击列名切换升序、降序和原顺序。可搜索昵称或平台，按产品、状态、分组组合筛选，保存本地列偏好。
- 任一窗口剩余不超过 40% 或采集失败时标记需关注。异常行可能保留上次成功的读数，请核对详情中的时间。没有对应窗口时显示「未返回」。详情列出全部已识别的百分比窗口、重置时间与最近 25 次采样曲线。
- 每个账号默认每 30 分钟采集一次。刷新存在一分钟冷却，子进程串行运行。支持深色模式和系统减少动态效果设置。

- 列表支持每页 5、10、20 或 50 条，按条件筛选后回到第一页。下拉菜单支持方向键、回车和退出键。
- 采集时读取官方工具返回的套餐字段。若额度结果未给出套餐，Codex 会额外查询 `account/read`。面板仅展示已识别的名称，例如 Plus 和 Pro。部分 Antigravity 版本无套餐信息，此时显示「未识别」。可在搜索框输入套餐名。

## 账号管理

可先用 `{"Profiles":[],"Interval":30,"Zone":"Asia/Shanghai"}` 启动空面板。点击空状态中央或总览右上角的「新增账号」，创建 ChatGPT 或 Antigravity 账号，只需填写昵称和分组。Claude 仅提供未接入标识。新账号默认暂停、默认预热计划为 `0 6,11,16,21 * * *`，并自动弹出服务器 OAuth 登录窗口；登录完成后会自动拉取账号可用模型列表并默认选取最低消耗模型。

- **ChatGPT**：支持「OAuth 链接 + 回调地址」（默认，粘贴浏览器跳转后的完整 `http://localhost:1455/auth/callback?...`）和「设备码登录」（复制一次性设备码后自动轮询完成）两种方式。
- **Antigravity**：生成 Google OAuth 链接，在干净浏览器完成授权后粘贴授权码或完整回调 URL。

后续也可在账号行的「管理」弹窗中随时点击「网页 OAuth 登录 / 重新登录」。生成的链接不会作为可点击超链接打开，便于你复制到隔离浏览器或配合代理完成登录。仅支持可信管理员使用；终端手动登录仍作为备用保留。

面板托管账号可以改名、暂停和移除。移除默认保留主目录，另行勾选才会永久清理该账号目录。已有事件仍按 200 条上限保留。静态配置的账号请在配置文件中增删、改名。备份时应一起保护状态文件和 profiles 目录。

## 接入账号

先安装需要的官方工具，确保服务用户的 PATH 能找到可执行文件。使用自己的订阅账号，遵循服务商条款。此项目与两家厂商没有隶属关系，无法保证账号不会受到限制。

| 平台 | 采集方式 | 定时任务 |
| --- | --- | --- |
| [Codex](https://github.com/openai/codex/tree/main/codex-rs/app-server) | `codex app-server` 标准输入输出，调用 `account/rateLimits/read` | `codex exec` 临时会话、只读沙箱 |
| [Google Antigravity](https://antigravity.google/docs/cli/commands/usage/) | `agy usage --json`，需要 1.5.22 或更新版本，预热按 1.6.3 参数实现 | `agy -p` |

1. 使用专用非特权用户。将 [示例配置](config.example.json) 复制为 `config.json`，删除不用的账号，设置昵称和已存在的独立绝对主目录。配置目录仅服务用户可写。下例以已获授权的服务用户运行。
2. 在每个独立目录中用对应官方工具登录。请勿向网页粘贴令牌。不要让其他程序同时写入该目录。示例中的 Google 账号采用订阅登录，API 密钥不适用。

```sh
umask 077
mkdir -p /var/lib/quotalume/work /var/lib/quotalume/design
(
  export HOME=/var/lib/quotalume/work
  export CODEX_HOME="$HOME/.codex" XDG_CONFIG_HOME="$HOME/.config"
  cd "$HOME" && codex login
)
(
  export HOME=/var/lib/quotalume/design
  export XDG_CONFIG_HOME="$HOME/.config"
  cd "$HOME" && agy login
)
```

3. 通过服务管理器的私有环境配置注入 `QL_PASSWORD`（至少 12 字节，建议随机生成）。前台调试可用 Bash 隐藏输入。

```bash
read -rs -p '面板密码：' QL_PASSWORD
export QL_PASSWORD
./quotalume-linux-amd64 -config ./config.json -port 8787
```

4. 仅监听 IPv4 回环。远程访问请使用受保护的隧道，网页用户名为 `admin`，密码为上述值。会话有效期为 12 小时，退出或服务重启后失效。连续登录失败 10 次会短暂限制登录。若通过反向代理发布，务必启用 HTTPS、限制访问并覆盖 `X-Forwarded-Proto` 为 `https`，把上游 Host 设为 `127.0.0.1:8787`（端口随配置调整）。切勿公开演示实例或使用明文公网代理。
5. 先与官方工具逐账号核对两个窗口和登录身份。独立 HOME 只是目录分离，同一系统用户下的工具仍可能共享系统密钥环。服务不会直接解析令牌文件，也不会自动接管失效登录。登录异常时在对应目录通过官方工具重新认证。

## 预热与通知

预热计划支持标准 5 段 **Cron 表达式**（分 时 日 月 周，每日最多 24 次，如 `0 6,16 * * *`、`0 8 * * 1-5`）及旧格式时间点（如 `06:00,16:00`）。新账号默认配置为 `0 6,11,16,21 * * *`，点击总览账号行的预热计划即可修改 Cron 表达式、点击快捷预设，并从真实下拉模型列表中切换预热模型（支持随时点击「刷新模型列表」）。清空计划并保存即可停用。计划按 Zone 运行，默认北京时间。按分钟边界后 12 秒开始检查，最多补最近 10 分钟内的一个计划。普通采集对齐时间边界，另在已知重置点后 12 秒触发复查。排队、网络、服务暂停都可能导致延迟。每份配置只启动一个实例。

执行前先查额度，若 5 小时窗口已在使用或任一窗口耗尽则跳过。遇到临近重置会在重置后复查，查询失败时只重试读取。发起对话前先写入本次执行时间，宁可漏一次也不自动重复发送。用一个简短请求要求只回复 42，6 秒后复查五小时重置时间。请求可能消耗真实额度或产生费用，不保证启动新周期，不要用来规避限制。

模型列表由官方工具动态拉取（Codex 通过 `app-server` 的 `model/list`，Antigravity 通过 `agy models`），登录或首次采集后自动选取最低消耗模型（例如 `gpt-5.6-luna`、`gemini-4-hydrogen-low`），也可在「配置预热」弹窗中下拉切换或留空采用自动最低。两者都请求低推理强度，版本不兼容时不会自动切换到其他模型。Codex 使用临时会话，Antigravity 仅在官方 JSON 返回本次有效会话编号时调用定向清理。临时工作目录用完删除，不扫描或清空历史目录。中断、缓存和无法确认归属的记录仍可能占用磁盘。

可选邮件使用隐式 TLS 465 端口。通过私有环境配置设置 `QL_SMTP_HOST`、`QL_SMTP_USER`（发件邮箱）、`QL_SMTP_PASSWORD` 和 `QL_SMTP_TO`。设置主机后，异常、偏低、耗尽或恢复等状态变化时发送昵称和额度信息。发送失败记录在服务日志中。

## 数据与维护

- `Interval` 单位为分钟，最小为 5。采集超时 35 秒，预热超时 90 秒。不同 CLI 版本、套餐和模型返回的字段可能不同。仅显示可识别的百分比，不推算未返回的额度。
- 计划、最近 672 次采样和 200 条事件保存到配置文件旁的 `.state` 文件。采用临时文件替换。备份时保护好配置、状态和登录目录。昵称、平台或主目录改变后原计划不会自动沿用，原目录内换号前请先关闭计划。
- 需要 Go 1.25 或更高版本。运行 `go test ./...`、`go vet ./...`、`go build -trimpath -ldflags="-s -w" -o quotalume .`。Linux 测试用模拟命令行程序，不需要账号。

图标来自 [Simple Icons](https://github.com/simple-icons/simple-icons/tree/13.21.0) 与 [LobeHub Icons](https://github.com/lobehub/lobe-icons)（见 [图标许可](ICONS-LICENSE)）。各品牌归原权利人所有。
