package agent

import "testing"

func TestContextUsageCodex(t *testing.T) {
	c := new(codexClient)
	c.setActiveTurnID("current")
	sample := func(turn string, n int) {
		p := codexThreadTokenUsageParams("thread", turn, map[string]any{"totalTokens": 9900000.0}, map[string]any{"totalTokens": float64(n)})
		p["tokenUsage"].(map[string]any)["modelContextWindow"] = 258400.0
		c.updateThreadTokenUsage(p)
	}
	sample("prior", 258400)
	sample("current", 248636)
	sample("current", 18791)
	_, s := c.turnUsage()
	if s == nil || *s != (ContextUsage{Used: 18791, Peak: 248636, Window: 258400}) {
		t.Fatal(s)
	}
	c.attachTurnHooks(codexTurnHooks{preserveUsageBaseline: true})
	if _, v := c.turnUsage(); v != nil {
		t.Fatal(v)
	}
}
func TestContextUsageACP(t *testing.T) {
	s := new(antigravityACPStream)
	s.acceptUpdate("usage_update", []byte(`{"used":38,"size":100}`))
	s.acceptUpdate("usage_update", []byte(`{"usage":{"inputTokens":200000}}`))
	if s.contextUsage.Used != 38 || s.contextUsage.Window != 100 {
		t.Fatal(s.contextUsage)
	}
}
