package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type Limit struct {
	Name  string
	Left  int
	Reset int64
}

type ModelOption struct {
	ID    string
	Label string
}

var invalid = errors.New("未获得有效额度")

func parseCodexModels(b []byte) []ModelOption {
	var r struct {
		Data []struct {
			ID          string `json:"id"`
			DisplayName string `json:"displayName"`
			Hidden      bool   `json:"hidden"`
		} `json:"data"`
	}
	if json.Unmarshal(b, &r) != nil {
		return nil
	}
	seen := map[string]bool{}
	var out []ModelOption
	for _, m := range r.Data {
		id := strings.TrimSpace(m.ID)
		if m.Hidden || id == "" || !modelID.MatchString(id) || seen[id] {
			continue
		}
		seen[id] = true
		label := strings.TrimSpace(m.DisplayName)
		if label == "" {
			label = id
		}
		out = append(out, ModelOption{ID: id, Label: label})
	}
	return out
}

func parseAgyModels(b []byte) []ModelOption {
	clean := stripANSI(string(b))
	seen := map[string]bool{}
	var out []ModelOption
	for _, line := range strings.Split(clean, "\n") {
		line = strings.TrimSpace(line)
		id, label, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		id = strings.TrimSpace(id)
		label = strings.TrimSpace(label)
		if id == "" || !modelID.MatchString(id) || seen[id] {
			continue
		}
		seen[id] = true
		if label == "" {
			label = id
		}
		out = append(out, ModelOption{ID: id, Label: label})
	}
	return out
}

func pickLowestModel(provider string, list []ModelOption) string {
	_ = provider
	if len(list) == 0 {
		return ""
	}
	scoreModel := func(m ModelOption) int {
		s := strings.ToLower(m.ID + " " + m.Label)
		base := 45
		switch {
		case strings.Contains(s, "flash-lite") || strings.Contains(s, "flash_lite") || strings.Contains(s, "nano") || strings.Contains(s, "lite") || strings.Contains(s, "micro"):
			base = 10
		case strings.Contains(s, "flash") || strings.Contains(s, "mini") || strings.Contains(s, "luna") || strings.Contains(s, "haiku") || strings.Contains(s, "spark") || strings.Contains(s, "hydrogen") || strings.Contains(s, "small"):
			base = 20
		case strings.Contains(s, "helium") || strings.Contains(s, "carbon") || strings.Contains(s, "sol") || strings.Contains(s, "terra"):
			base = 30
		case strings.Contains(s, "sonnet"):
			base = 40
		case strings.Contains(s, "neon") || strings.Contains(s, "astra") || strings.Contains(s, "pro"):
			base = 50
		case strings.Contains(s, "opus") || strings.Contains(s, "orchestrator") || strings.Contains(s, "ultra"):
			base = 60
		}
		effort := 2
		switch {
		case strings.Contains(s, "-low") || strings.Contains(s, "(low)"):
			effort = 0
		case strings.Contains(s, "-medium") || strings.Contains(s, "(medium)"):
			effort = 3
		case strings.Contains(s, "-high") || strings.Contains(s, "(high)"):
			effort = 6
		case strings.Contains(s, "-xhigh") || strings.Contains(s, "(xhigh)"):
			effort = 8
		}
		return base + effort
	}
	bestID := list[0].ID
	bestScore := scoreModel(list[0])
	for _, m := range list[1:] {
		sc := scoreModel(m)
		// 同分时偏好靠后的条目（通常为更轻量或更低成本的旧代际模型，如 gpt-5.6-luna）。
		if sc <= bestScore {
			bestScore = sc
			bestID = m.ID
		}
	}
	return bestID
}

func demoModels(provider string) []ModelOption {
	if provider == "gemini" {
		return []ModelOption{
			{ID: "gemini-4-neon-high", Label: "Gemini Neon (High)"},
			{ID: "gemini-4-carbon-medium", Label: "Gemini Carbon (Medium)"},
			{ID: "gemini-4-hydrogen-low", Label: "Gemini Hydrogen (Low)"},
		}
	}
	return []ModelOption{
		{ID: "gpt-6.3-astra", Label: "GPT-6.3-Astra"},
		{ID: "gpt-6.2-sol", Label: "GPT-6.2-Sol"},
		{ID: "gpt-6-luna", Label: "GPT-6-Luna"},
		{ID: "gpt-5.6-luna", Label: "GPT-5.6-Luna"},
	}
}

func listModels(p Profile) ([]ModelOption, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	if p.Provider == "gemini" {
		b, err := command(ctx, p, "models").Output()
		if err != nil {
			return nil, err
		}
		list := parseAgyModels(b)
		if len(list) == 0 {
			return nil, invalid
		}
		return list, nil
	}
	cmd := command(ctx, p, "app-server")
	in, e := cmd.StdinPipe()
	if e != nil {
		return nil, e
	}
	out, e := cmd.StdoutPipe()
	if e != nil {
		return nil, e
	}
	if e = cmd.Start(); e != nil {
		return nil, e
	}
	defer func() { in.Close(); cancel(); cmd.Wait() }()
	enc := json.NewEncoder(in)
	scan := bufio.NewScanner(out)
	scan.Buffer(nil, 4<<20)
	rpc := func(id int, method string, params any) (json.RawMessage, error) {
		if err := enc.Encode(map[string]any{"id": id, "method": method, "params": params}); err != nil {
			return nil, err
		}
		for scan.Scan() {
			var msg struct {
				ID     int
				Result json.RawMessage
			}
			if json.Unmarshal(scan.Bytes(), &msg) == nil && msg.ID == id {
				return msg.Result, nil
			}
		}
		return nil, invalid
	}
	init, e := rpc(1, "initialize", map[string]any{"clientInfo": map[string]string{"name": "quotalume", "version": "0.3.0"}})
	if e != nil || len(init) == 0 {
		return nil, invalid
	}
	if e = enc.Encode(map[string]string{"method": "initialized"}); e != nil {
		return nil, e
	}
	data, e := rpc(2, "model/list", map[string]any{})
	if e != nil {
		return nil, e
	}
	list := parseCodexModels(data)
	if len(list) == 0 {
		return nil, invalid
	}
	return list, nil
}

func parseCodex(b []byte) ([]Limit, error) {
	type window struct {
		Used    *float64 `json:"usedPercent"`
		Minutes int      `json:"windowDurationMins"`
		Reset   int64    `json:"resetsAt"`
	}
	type quota struct {
		Primary, Secondary *window
		LimitName          string
	}
	var r struct {
		RateLimits          quota
		RateLimitsByLimitId map[string]quota
	}
	if json.Unmarshal(b, &r) != nil {
		return nil, invalid
	}
	if len(r.RateLimitsByLimitId) == 0 {
		r.RateLimitsByLimitId = map[string]quota{"codex": r.RateLimits}
	}
	var out []Limit
	for id, q := range r.RateLimitsByLimitId {
		for i, w := range []*window{q.Primary, q.Secondary} {
			if w == nil || w.Used == nil || *w.Used < 0 {
				continue
			}
			name := []string{"主额度", "次额度"}[i]
			switch {
			case w.Minutes == 10080:
				name = "每周"
			case w.Minutes > 0 && w.Minutes%60 == 0:
				name = fmt.Sprintf("%d 小时", w.Minutes/60)
			case w.Minutes > 0:
				name = fmt.Sprintf("%d 分钟", w.Minutes)
			}
			if id != "codex" {
				if q.LimitName != "" {
					id = q.LimitName
				}
				name = id + " · " + name
			}
			out = append(out, Limit{name, max(0, 100-int(math.Round(*w.Used))), w.Reset})
		}
	}
	if len(out) == 0 {
		return nil, invalid
	}
	return out, nil
}
func parseAgy(b []byte) ([]Limit, error) {
	type bucket struct {
		Name, Window, ResetTime string
		Reset                   string `json:"reset_time"`
		RemainingFraction       *float64
		Fraction                *float64 `json:"remaining_fraction"`
	}
	type group struct {
		Name    string
		Buckets []bucket
	}
	var r struct {
		Groups  []group
		Command struct {
			Name string
			Data struct{ Groups []group }
		}
	}
	if json.Unmarshal(b, &r) != nil {
		return nil, invalid
	}
	if r.Command.Name == "usage" {
		r.Groups = r.Command.Data.Groups
	}
	var out []Limit
	for _, g := range r.Groups {
		for _, w := range g.Buckets {
			f := w.Fraction
			if f == nil {
				f = w.RemainingFraction
			}
			if f == nil || *f < 0 || *f > 1 {
				continue
			}
			if w.Reset == "" {
				w.Reset = w.ResetTime
			}
			t, _ := time.Parse(time.RFC3339, w.Reset)
			n := w.Name
			switch strings.ToLower(w.Window) {
			case "weekly":
				n = "每周"
			case "five_hour", "five_hours", "5h":
				n = "5 小时"
			case "daily":
				n = "每日"
			}
			if strings.Contains(w.Name, "Weekly") {
				n = "每周"
			}
			if strings.Contains(w.Name, "Five Hour") {
				n = "5 小时"
			}
			out = append(out, Limit{strings.TrimSuffix(g.Name, " Models") + " · " + n, int(math.Round(*f * 100)), max(int64(0), t.Unix())})
		}
	}
	if len(out) == 0 {
		return nil, invalid
	}
	return out, nil
}

func command(ctx context.Context, p Profile, args ...string) *exec.Cmd {
	bin := "codex"
	if p.Provider == "gemini" {
		bin = "agy"
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = p.Home
	// 只向子进程传递运行所需的基础环境，不传递服务密码或 API 密钥。
	for _, k := range []string{"PATH", "LANG", "LC_ALL", "SystemRoot", "TEMP", "TMP", "PATHEXT", "SSL_CERT_FILE", "SSL_CERT_DIR"} {
		if v := os.Getenv(k); v != "" {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	cmd.Env = append(cmd.Env, "HOME="+p.Home, "USERPROFILE="+p.Home, "CODEX_HOME="+filepath.Join(p.Home, ".codex"), "XDG_CONFIG_HOME="+filepath.Join(p.Home, ".config"), "NO_COLOR=1")
	cmd.WaitDelay = 2 * time.Second
	return cmd
}

// 仅读取官方返回的明确套餐字段，忽略邮箱、标识符和未知枚举。
func planName(b []byte) string {
	var data map[string]any
	if json.Unmarshal(b, &data) != nil {
		return ""
	}
	for _, path := range []string{"account", "rateLimits", "rateLimitsByLimitId.codex", "command.data", "data", ""} {
		node := data
		if path != "" {
			for _, k := range strings.Split(path, ".") {
				node, _ = node[k].(map[string]any)
			}
		}
		for _, k := range []string{"planType", "plan_type", "subscriptionTier", "subscription_tier", "tier", "plan"} {
			name, _ := node[k].(string)
			switch strings.ToLower(strings.TrimSpace(name)) {
			case "plus":
				return "Plus"
			case "pro":
				return "Pro"
			case "prolite", "pro_lite", "pro-lite":
				return "Pro Lite"
			case "promax", "pro_max", "pro-max":
				return "Pro Max"
			case "self_serve_business_prolite":
				return "Business Pro Lite"
			case "self_serve_business_usage_based":
				return "Business 按量"
			case "enterprise_cbp_automation":
				return "Enterprise 自动化"
			case "enterprise_cbp_usage_based":
				return "Enterprise 按量"
			case "edu_plus":
				return "Edu Plus"
			case "edu_pro":
				return "Edu Pro"
			case "sci":
				return "Sci"
			case "sci_plus":
				return "Sci Plus"
			case "free":
				return "Free"
			case "go":
				return "Go"
			case "team":
				return "Team"
			case "business":
				return "Business"
			case "enterprise":
				return "Enterprise"
			case "edu":
				return "Edu"
			case "google ai pro", "google_ai_pro":
				return "Google AI Pro"
			case "google ai ultra", "google_ai_ultra", "ultra":
				return "Google AI Ultra"
			case "google ai plus", "google_ai_plus":
				return "Google AI Plus"
			}
		}
	}
	return ""
}
func probe(p Profile, plan *string, models *[]ModelOption) ([]Limit, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	if p.Provider == "gemini" {
		b, err := command(ctx, p, "usage", "--json").Output()
		if err != nil {
			return nil, err
		}
		*plan = planName(b)
		if models != nil && len(*models) == 0 {
			if list, merr := listModels(p); merr == nil && len(list) > 0 {
				*models = list
			}
		}
		return parseAgy(b)
	}
	cmd := command(ctx, p, "app-server")
	in, e := cmd.StdinPipe()
	if e != nil {
		return nil, e
	}
	out, e := cmd.StdoutPipe()
	if e != nil {
		return nil, e
	}
	if e = cmd.Start(); e != nil {
		return nil, e
	}
	defer func() { in.Close(); cancel(); cmd.Wait() }()
	enc := json.NewEncoder(in)
	scan := bufio.NewScanner(out)
	scan.Buffer(nil, 4<<20)
	rpc := func(id int, method string, params any) (json.RawMessage, error) {
		if err := enc.Encode(map[string]any{"id": id, "method": method, "params": params}); err != nil {
			return nil, err
		}
		for scan.Scan() {
			var msg struct {
				ID     int
				Result json.RawMessage
			}
			if json.Unmarshal(scan.Bytes(), &msg) == nil && msg.ID == id {
				return msg.Result, nil
			}
		}
		return nil, invalid
	}
	init, e := rpc(1, "initialize", map[string]any{"clientInfo": map[string]string{"name": "quotalume", "version": "0.3.0"}})
	if e != nil || len(init) == 0 {
		return nil, invalid
	}
	if e = enc.Encode(map[string]string{"method": "initialized"}); e != nil {
		return nil, e
	}
	b, e := rpc(2, "account/rateLimits/read", map[string]any{})
	if e != nil {
		return nil, e
	}
	*plan = planName(b)
	if *plan == "" {
		if data, e := rpc(3, "account/read", map[string]bool{"refreshToken": false}); e == nil {
			*plan = planName(data)
		}
	}
	if models != nil {
		if data, e := rpc(4, "model/list", map[string]any{}); e == nil {
			if list := parseCodexModels(data); len(list) > 0 {
				*models = list
			}
		}
	}
	return parseCodex(b)
}

var conversationID = regexp.MustCompile("^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$")

func warm(p Profile, model string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	dir, e := os.MkdirTemp("", "ql-")
	if e != nil {
		return "", e
	}
	defer os.RemoveAll(dir)
	args := []string{"exec", "--ephemeral", "--skip-git-repo-check", "--sandbox", "read-only", "--ignore-user-config", "--effort", "low"}
	if p.Provider == "gemini" {
		args = []string{"--no-server", "--disable-slash-commands", "--log-file", filepath.Join(dir, "agy.log"), "--effort", "low", "--output-format", "json"}
	}
	if model != "" {
		args = append(args, "--model", model)
	}
	if p.Provider == "gemini" {
		args = append(args, "-p")
	}
	cmd := command(ctx, p, append(args, "Reply 42 only. No tools.")...)
	cmd.Dir = dir
	cmd.Env = append(cmd.Env, "TMPDIR="+dir, "TMP="+dir, "TEMP="+dir)
	b, e := cmd.Output()
	if e != nil {
		return "", e
	}
	if p.Provider == "codex" {
		if strings.TrimSpace(string(b)) != "42" {
			return "", invalid
		}
		return "", nil
	}
	var result struct {
		ConversationID string
		ID             string `json:"conversation_id"`
	}
	if json.Unmarshal(b, &result) != nil {
		return "；无法确认会话编号，未清理", nil
	}
	if result.ID == "" {
		result.ID = result.ConversationID
	}
	if !conversationID.MatchString(result.ID) {
		return "；未获得会话编号，未清理", nil
	}
	if command(ctx, p, "conversations", "clean", "--yes", result.ID).Run() != nil {
		return "；会话清理失败", nil
	}
	return "；已请求清理本次会话", nil
}
