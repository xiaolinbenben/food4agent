package httpapi

import (
	"crypto/sha256"
	"log"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

var crawler = regexp.MustCompile("(?i)GPTBot|ChatGPT-User|OAI-SearchBot|ClaudeBot|PerplexityBot|Google-Extended|Bytespider")
var monitor = regexp.MustCompile("(?i)food4agent-ops|uptimerobot|healthcheck|spider|crawler|bot/")

func (r *publicRegistry) track(c *gin.Context, kind, name string) {
	ua := c.Request.UserAgent()
	if c.Writer.Status() != 200 || c.Request.Header.Get("Range") != "" || c.GetHeader("Purpose") == "prefetch" || len(ua) > 512 {
		return
	}
	source := ""
	if agent := crawler.FindString(ua); kind == "wiki" && agent != "" {
		kind = "crawler"
		source = strings.ToLower(agent)
	} else if agent != "" || monitor.MatchString(ua) {
		return
	} else if kind == "wiki" {
		if ref, err := url.Parse(c.Request.Referer()); err == nil && ref.Hostname() != "" && len(ref.Hostname()) <= 253 && ref.Host != c.Request.Host && ref.Hostname() != "food4agent.com" {
			source = strings.ToLower(ref.Hostname())
		}
	}
	now := time.Now().UTC()
	id := sha256.Sum256([]byte(strings.Join([]string{c.ClientIP(), ua, kind, name}, "\x00")))
	r.lock.Lock()
	if r.seen == nil || now.Sub(r.sweep) > time.Minute {
		recent := map[[32]byte]time.Time{}
		for key, at := range r.seen {
			if now.Sub(at) < time.Minute {
				recent[key] = at
			}
		}
		r.seen = recent
		r.sweep = now
	}
	dup := now.Sub(r.seen[id]) < time.Minute
	if !dup {
		r.seen[id] = now
	}
	r.lock.Unlock()
	if !dup {
		if err := r.skills.Count(kind, name, source, now); err != nil {
			log.Printf("运营统计失败: %v", err)
		}
	}
}
