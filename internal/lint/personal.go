package lint

import (
	"regexp"
	"sort"
	"strings"
)

type span struct{ start, end int }

// detector returns the byte spans of one kind of personal data in a line.
type detector func(line string) []span

var (
	emailRe = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}`)
	homeRe  = regexp.MustCompile(`(?:/Users/|/home/|[A-Za-z]:\\{1,2}Users\\{1,2})([A-Za-z0-9._-]+)`)
	hostRe  = regexp.MustCompile(`\b[A-Za-z0-9][A-Za-z0-9-]*(?:\.[A-Za-z0-9-]+)*\.(?:local|lan|internal|home|corp|intranet|ts\.net)\b`)
	ipRe    = regexp.MustCompile(`\b(?:10\.\d{1,3}\.\d{1,3}\.\d{1,3}|192\.168\.\d{1,3}\.\d{1,3}|172\.(?:1[6-9]|2\d|3[01])\.\d{1,3}\.\d{1,3})\b`)
	phoneRe = regexp.MustCompile(`(?:\+\d{1,3}[ .-]?)?(?:\(\d{3}\)\s?|\b\d{3}[ .-])\d{3}[ .-]\d{4}\b|\+\d{1,3}[ .-]\d{2,4}[ .-]\d{3,4}[ .-]?\d{3,4}\b`)
)

var placeholderMail = map[string]bool{"example.com": true, "example.org": true, "example.net": true, "localhost": true,
	"users.noreply.github.com": true}

var placeholderHome = map[string]bool{"you": true, "yourname": true, "user": true, "username": true, "name": true,
	"me": true, "example": true, "runner": true, "vscode": true, "node": true, "ubuntu": true, "app": true}

func detectEmail(line string) []span {
	var out []span
	for _, m := range emailRe.FindAllStringIndex(line, -1) {
		addr := strings.ToLower(line[m[0]:m[1]])
		local, domain, _ := strings.Cut(addr, "@")
		if placeholderMail[domain] || strings.HasSuffix(domain, ".example") || local == "git" ||
			strings.Contains(local, "noreply") || strings.Contains(local, "no-reply") {
			continue
		}
		out = append(out, span{m[0], m[1]})
	}
	return out
}

func detectHome(line string) []span {
	var out []span
	for _, m := range homeRe.FindAllStringSubmatchIndex(line, -1) {
		if placeholderHome[strings.ToLower(line[m[2]:m[3]])] {
			continue
		}
		out = append(out, span{m[0], m[1]})
	}
	return out
}

func detectHost(line string) []span {
	var out []span
	for _, m := range hostRe.FindAllStringIndex(line, -1) {
		// A name like settings.local.json is a file, not a host.
		if rest := line[m[1]:]; len(rest) > 1 && rest[0] == '.' && isAlnum(rest[1]) {
			continue
		}
		out = append(out, span{m[0], m[1]})
	}
	for _, m := range ipRe.FindAllStringIndex(line, -1) {
		out = append(out, span{m[0], m[1]})
	}
	return out
}

func detectPhone(line string) []span {
	var out []span
	for _, m := range phoneRe.FindAllStringIndex(line, -1) {
		out = append(out, span{m[0], m[1]})
	}
	return out
}

func isAlnum(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

var allDetectors = []detector{detectEmail, detectHome, detectHost, detectPhone}

// redact hides personal data so a report never repeats it.
func redact(line string) string {
	var sp []span
	for _, d := range allDetectors {
		sp = append(sp, d(line)...)
	}
	if len(sp) == 0 {
		return line
	}
	sort.Slice(sp, func(i, j int) bool { return sp[i].start < sp[j].start })
	var b strings.Builder
	pos := 0
	for _, s := range sp {
		if s.start < pos {
			continue
		}
		b.WriteString(line[pos:s.start])
		b.WriteString("[redacted]")
		pos = s.end
	}
	b.WriteString(line[pos:])
	return b.String()
}
