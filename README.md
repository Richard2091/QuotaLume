# QuotaLume

轻量自托管的 Codex 与 Gemini 额度面板。一个 Go 可执行文件，内嵌中文界面，无前端构建步骤、外部字体或数据库服务依赖。真实模式面向 Linux。

![使用虚构数据的总览](preview.png)

[手机布局](mobile.png) · [下载发行版](https://github.com/Richard2091/QuotaLume/releases)

## 先试用

下载对应平台的文件。Linux 下执行以下命令，Windows 使用 `quotalume-windows-amd64.exe -demo`。

```sh
chmod +x quotalume-linux-amd64
./quotalume-linux-amd64 -demo
```

打开 [本机面板](http://127.0.0.1:8787)。演示模式只用内存中的虚构数据，不读取真实配置、不发信、不运行模型，重启还原。

## 日常使用

- 账号表并排展示 5 小时和每周剩余比例、距重置时间。点击列名切换升序、降序和原顺序。可搜索昵称或平台，筛选需关注、一小时内重置和已启用预热的账号。
- 任一窗口剩余不超过 40% 或采集失败时标记需关注。异常行可能保留上次成功的读数，请核对详情中的时间。没有对应窗口时显示「未返回」。详情列出全部已识别的百分比窗口、重置时间与最近 25 次采样曲线。
- 每个账号默认每 30 分钟采集一次。刷新存在一分钟冷却，子进程串行运行。支持深色模式和系统减少动态效果设置。

## 接入账号

先安装需要的官方工具，确保服务用户的 PATH 能找到可执行文件。使用自己的订阅账号，遵循服务商条款。此项目与两家厂商没有隶属关系，无法保证账号不会受到限制。

| 平台 | 采集方式 | 定时任务 |
| --- | --- | --- |
| [Codex](https://github.com/openai/codex/tree/main/codex-rs/app-server) | `codex app-server` 标准输入输出，调用 `account/rateLimits/read` | `codex exec` 临时会话、只读沙箱 |
| [Google Antigravity](https://antigravity.google/docs/cli/commands/usage/) | `agy usage --json`，需要 1.5.22 或更新版本 | `agy -p` |

1. 使用专用非特权用户。将 [示例配置](config.example.json) 复制为 `config.json`，删除不用的账号，设置唯一昵称和已存在的独立绝对主目录。配置目录仅服务用户可写。下例以已获授权的服务用户运行。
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

4. 仅监听 IPv4 回环。远程访问请使用受保护的隧道，浏览器用户名任意，密码为上述值。若通过反向代理发布，务必启用 HTTPS、限制访问并把上游 Host 设为 `127.0.0.1:8787`（端口随配置调整）。切勿公开演示实例或使用明文公网代理。
5. 先与官方工具逐账号核对两个窗口和登录身份。独立 HOME 只是目录分离，同一系统用户下的工具仍可能共享系统密钥环。服务不会直接解析令牌文件，也不会自动接管失效登录。登录异常时在对应目录通过官方工具重新认证。

## 预热与通知

预热默认关闭。点击账号行的时钟或「定时预热」，每天最多四个时间点，例如 `06:00,16:00`。清空保存即可停用。计划按 Zone 运行，默认北京时间。服务离线不补跑，已排队的任务可能稍后执行。每份配置只启动一个实例。

执行前先查额度，采集失败或任一窗口耗尽时跳过。任务向官方工具提交一道固定算术题，要求不使用工具，完成后等待 4 秒再次查询并记录重置时间是否推迟。会消耗真实额度，可能产生费用或会话记录。重置时间变化不代表确定的因果关系。不要用来规避使用限制。

可选邮件使用隐式 TLS 465 端口。通过私有环境配置设置 `QL_SMTP_HOST`、`QL_SMTP_USER`（发件邮箱）、`QL_SMTP_PASSWORD` 和 `QL_SMTP_TO`。设置主机后，异常、偏低、耗尽或恢复等状态变化时发送昵称和额度信息。发送失败记录在服务日志中。

## 数据与维护

- `Interval` 单位为分钟，最小为 5。采集超时 35 秒，预热超时 90 秒。不同 CLI 版本、套餐和模型返回的字段可能不同。仅显示可识别的百分比，不推算未返回的额度。
- 计划、最近 672 次采样和 200 条事件保存到配置文件旁的 `.state` 文件。采用临时文件替换。备份时保护好配置、状态和登录目录。昵称、平台或主目录改变后原计划不会自动沿用，原目录内换号前请先关闭计划。
- 需要 Go 1.24 或更高版本。运行 `go test ./...`、`go vet ./...`、`go build -trimpath -ldflags="-s -w" -o quotalume .`。Linux 测试用模拟命令行程序，不需要账号。
