package localai

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCodexQuotaProjection(t *testing.T) {
	var reply limitsReply
	if err := json.Unmarshal([]byte(`{"rateLimits":{"primary":{"usedPercent":80}},"rateLimitsByLimitId":{"model":{"primary":{"windowDurationMins":300,"usedPercent":100}},"codex":{"planType":"self_serve_business_prolite","primary":{"windowDurationMins":10080,"resetsAt":1870000000,"usedPercent":1},"secondary":null}}}`), &reply); err != nil {
		t.Fatal(err)
	}
	c := Client{}
	applyLimits(&c, reply)
	if c.Plan != "self_serve_business_prolite" || len(c.Windows) != 2 || c.Windows[0].Remaining != 99 || c.Windows[0].Minutes != 10080 || c.Windows[0].ResetsAt != 1870000000 || c.Windows[1].Remaining != 0 {
		t.Fatal(c)
	}
	c = Client{}
	applyLimits(&c, limitsReply{RateLimits: &bucket{Primary: &quotaWindow{}, Secondary: &quotaWindow{UsedPercent: new(0.0)}}})
	if len(c.Windows) != 1 || c.Windows[0].Remaining != 100 {
		t.Fatal(c)
	}
}
func TestStatusNeverMarshalsAccount(t *testing.T) {
	var x accountInfo
	if err := json.Unmarshal([]byte(`{"type":"chatgpt","planType":"plus","email":"user@example.com","accountId":"id","token":"fake"}`), &x); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(x)
	if strings.Contains(string(b), "@") || strings.Contains(string(b), "fake") || identifier("user@example.com") != "" {
		t.Fatal("unexpected account detail")
	}
}
