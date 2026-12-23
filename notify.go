package main

import (
	"crypto/tls"
	"fmt"
	"mime"
	"net"
	"net/smtp"
	"os"
	"strings"
	"time"
)

func alert(a Account) string {
	if a.Problem != "" {
		return "采集异常"
	}
	if len(a.History) == 0 {
		return ""
	}
	l := smallest(a.History[len(a.History)-1].Limits)
	if l.Left == 0 {
		return "额度耗尽"
	}
	if l.Left <= 40 {
		return "额度偏低"
	}
	return "正常"
}

// 仅使用隐式 TLS，收件人由服务的环境配置指定。
func notify(a Account, status string) error {
	host, user, to := os.Getenv("QL_SMTP_HOST"), os.Getenv("QL_SMTP_USER"), os.Getenv("QL_SMTP_TO")
	conn, e := tls.DialWithDialer(&net.Dialer{Timeout: 10 * time.Second}, "tcp", net.JoinHostPort(host, "465"), &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
	if e != nil {
		return e
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(15 * time.Second))
	client, e := smtp.NewClient(conn, host)
	if e != nil {
		return e
	}
	defer client.Close()
	if e = client.Auth(smtp.PlainAuth("", user, os.Getenv("QL_SMTP_PASSWORD"), host)); e != nil {
		return e
	}
	if e = client.Mail(user); e != nil {
		return e
	}
	if e = client.Rcpt(to); e != nil {
		return e
	}
	w, e := client.Data()
	if e != nil {
		return e
	}
	var body strings.Builder
	fmt.Fprintf(&body, "%s · %s\r\n", a.Name, status)
	if a.Problem == "" && len(a.History) > 0 {
		for _, l := range a.History[len(a.History)-1].Limits {
			fmt.Fprintf(&body, "%s 剩余 %d%%\r\n", l.Name, l.Left)
		}
	}
	if _, e = fmt.Fprintf(w, "From: %s\r\nTo: %s\r\nSubject: %s\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s", user, to, mime.BEncoding.Encode("UTF-8", "QuotaLume · "+status), body.String()); e != nil {
		return e
	}
	return w.Close()
}
