package main

import (
	"strconv"
	"strings"
	"time"
)

const slack = 12 * time.Second
const grace = 10 * time.Minute
const defaultWarmupCron = "0 6,11,16,21 * * *"

type cronSpec struct {
	min, hour, dom, month, dow map[int]bool
	domWild, dowWild           bool
}

func parseCronField(field string, minVal, maxVal int, wrapSeven bool) (map[int]bool, bool, bool) {
	if field == "" {
		return nil, false, false
	}
	wild := field == "*"
	set := make(map[int]bool)
	for _, part := range strings.Split(field, ",") {
		if part == "" {
			return nil, false, false
		}
		step := 1
		rangePart := part
		if strings.Contains(part, "/") {
			pieces := strings.Split(part, "/")
			if len(pieces) != 2 || pieces[0] == "" || pieces[1] == "" {
				return nil, false, false
			}
			n, err := strconv.Atoi(pieces[1])
			if err != nil || n < 1 || n > maxVal-minVal+1 {
				return nil, false, false
			}
			step = n
			rangePart = pieces[0]
		}
		var lo, hi int
		switch {
		case rangePart == "*":
			lo, hi = minVal, maxVal
		case strings.Contains(rangePart, "-"):
			bounds := strings.Split(rangePart, "-")
			if len(bounds) != 2 {
				return nil, false, false
			}
			var err error
			lo, err = strconv.Atoi(bounds[0])
			if err != nil {
				return nil, false, false
			}
			hi, err = strconv.Atoi(bounds[1])
			if err != nil || lo > hi {
				return nil, false, false
			}
		default:
			v, err := strconv.Atoi(rangePart)
			if err != nil {
				return nil, false, false
			}
			lo = v
			if strings.Contains(part, "/") {
				hi = maxVal
			} else {
				hi = v
			}
		}
		if lo < minVal || hi > maxVal {
			return nil, false, false
		}
		for v := lo; v <= hi; v += step {
			if wrapSeven && v == 7 {
				set[0] = true
			} else {
				set[v] = true
			}
		}
	}
	if len(set) == 0 {
		return nil, false, false
	}
	return set, wild, true
}

func parseCron(expr string) (*cronSpec, bool) {
	return parseCronWithMax(expr, 24)
}

func parseCronWithMax(expr string, maxPerDay int) (*cronSpec, bool) {
	fields := strings.Fields(strings.TrimSpace(expr))
	if len(fields) != 5 {
		return nil, false
	}
	minSet, _, ok := parseCronField(fields[0], 0, 59, false)
	if !ok {
		return nil, false
	}
	hourSet, _, ok := parseCronField(fields[1], 0, 23, false)
	if !ok {
		return nil, false
	}
	domSet, domWild, ok := parseCronField(fields[2], 1, 31, false)
	if !ok {
		return nil, false
	}
	monthSet, _, ok := parseCronField(fields[3], 1, 12, false)
	if !ok {
		return nil, false
	}
	dowSet, dowWild, ok := parseCronField(fields[4], 0, 7, true)
	if !ok {
		return nil, false
	}
	if perDay := len(minSet) * len(hourSet); perDay == 0 || perDay > maxPerDay {
		return nil, false
	}
	return &cronSpec{
		min:     minSet,
		hour:    hourSet,
		dom:     domSet,
		month:   monthSet,
		dow:     dowSet,
		domWild: domWild,
		dowWild: dowWild,
	}, true
}

func validUserSchedule(str string) bool {
	if str == "" || validLegacyTimes(str) {
		return true
	}
	_, ok := parseCronWithMax(str, userMaxCronRuns)
	return ok
}

func (c *cronSpec) match(t time.Time) bool {
	if !c.min[t.Minute()] || !c.hour[t.Hour()] || !c.month[int(t.Month())] {
		return false
	}
	domOK := c.dom[t.Day()]
	dowOK := c.dow[int(t.Weekday())]
	if c.domWild && c.dowWild {
		return true
	}
	if c.domWild {
		return dowOK
	}
	if c.dowWild {
		return domOK
	}
	return domOK || dowOK
}

func validLegacyTimes(str string) bool {
	if str == "" {
		return true
	}
	times := strings.Split(str, ",")
	if len(times) > 4 {
		return false
	}
	seen := map[string]bool{}
	for _, v := range times {
		_, e := time.Parse("15:04", v)
		if len(v) != 5 || e != nil || seen[v] {
			return false
		}
		seen[v] = true
	}
	return true
}

func valid(str string) bool {
	if str == "" {
		return true
	}
	if validLegacyTimes(str) {
		return true
	}
	_, ok := parseCron(str)
	return ok
}

func normalizeSchedule(str string) string {
	s := strings.TrimSpace(str)
	if s == "" {
		return ""
	}
	fields := strings.Fields(s)
	if len(fields) == 5 {
		return strings.Join(fields, " ")
	}
	return strings.ReplaceAll(strings.ReplaceAll(s, "，", ","), " ", "")
}

func scheduleMatch(expr string, t time.Time) bool {
	if expr == "" {
		return false
	}
	if c, ok := parseCron(expr); ok {
		return c.match(t)
	}
	return strings.Contains(","+expr+",", ","+t.Format("15:04")+",")
}

// 按本地时区的分钟边界检查，短暂停机可补最近一次，时间不提前。
func due(a Account, now time.Time) time.Time {
	if a.Disabled || a.Schedule == "" {
		return time.Time{}
	}
	for t := now.Truncate(time.Minute); now.Sub(t) <= grace; t = t.Add(-time.Minute) {
		if !scheduleMatch(a.Schedule, t) {
			continue
		}
		if a.LastRun >= t.Format("2006-01-02 15:04") || now.Before(t.Add(slack)) || now.Unix() < a.RetryAt {
			return time.Time{}
		}
		return t
	}
	return time.Time{}
}
func boundary(now time.Time, minutes int) int64 {
	t := now.Add(-slack)
	_, offset := t.Zone()
	n := int64(minutes) * 60
	return (t.Unix()+int64(offset))/n*n - int64(offset) + int64(slack/time.Second)
}
func short(l Limit) bool { return l.Name == "5 小时" || strings.HasSuffix(l.Name, " · 5 小时") }
func decide(l []Limit, now, slot time.Time) (string, int64) {
	if now.Sub(slot) > grace {
		return "排队超时，未发起预热", 0
	}
	var wait int64
	for _, v := range l {
		if !short(v) && v.Left != 0 {
			continue
		}
		if v.Reset > 0 && v.Reset <= slot.Add(grace-slack).Unix() && v.Reset+12 > now.Unix() {
			wait = max(wait, v.Reset+12)
		}
	}
	if wait > 0 {
		return "等待额度窗口重置后复查", wait
	}
	for _, v := range l {
		if v.Left == 0 {
			if v.Reset > 0 && v.Reset <= now.Unix() && now.Add(time.Minute).Before(slot.Add(grace)) {
				return "额度尚未恢复，稍后复查", now.Unix() + 60
			}
			return "额度耗尽，跳过预热", 0
		}
		if short(v) && v.Reset > now.Unix() && (v.Left < 100 || v.Reset-now.Unix() < 5*3600-60) {
			return "五小时窗口已启动，跳过预热", 0
		}
	}
	return "", 0
}
func (s *Server) tick(now time.Time) {
	s.Lock()
	defer s.Unlock()
	if s.Demo {
		return
	}
	now = now.In(s.zone)
	n := len(s.Accounts)
	if n == 0 {
		return
	}
	startIdx := s.tickCursor % n
	s.tickCursor = (startIdx + 1) % n
	for off := 0; off < n; off++ {
		i := (startIdx + off) % n
		a := s.Accounts[i]
		if a.Disabled || a.Busy {
			continue
		}
		slot := due(a, now)
		refresh := boundary(now, s.Interval) > a.Checked
		if len(a.History) > 0 {
			for _, l := range a.History[len(a.History)-1].Limits {
				if l.Reset > 0 && l.Reset+12 > a.Checked && l.Reset+12 <= now.Unix() {
					refresh = true
				}
			}
		}
		if !slot.IsZero() || refresh {
			s.start(i, slot)
		}
	}
}
