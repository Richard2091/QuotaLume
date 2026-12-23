package main

import (
	"strings"
	"time"
)

const slack = 12 * time.Second
const grace = 10 * time.Minute

// 按本地时区的分钟边界检查，短暂停机可补最近一次，时间不提前。
func due(a Account, now time.Time) time.Time {
	if a.Disabled || a.Schedule == "" {
		return time.Time{}
	}
	for t := now.Truncate(time.Minute); now.Sub(t) <= grace; t = t.Add(-time.Minute) {
		if !strings.Contains(","+a.Schedule+",", ","+t.Format("15:04")+",") {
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
		if short(v) && v.Reset > now.Unix() && v.Left < 100 {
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
	for i, a := range s.Accounts {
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
