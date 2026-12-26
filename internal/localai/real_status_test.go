package localai

import (
	"context"
	"os"
	"testing"
	"time"
)

// The live check is deliberately opt-in. It creates no thread, sends no
// messages and requests neither login nor a token refresh.
func TestLocalCodexStatus(t *testing.T) {
	if os.Getenv("OMNIKIT_CODEX_STATUS_TEST") != "1" {
		t.Skip("set OMNIKIT_CODEX_STATUS_TEST=1 to query the logged-in Codex client")
	}
	cli, ok := locate("codex")
	if !ok {
		t.Fatal("Codex CLI is not installed")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	result := readCodex(ctx, cli)
	t.Logf("client=%s state=%s planPresent=%t windows=%d issue=%q", result.ID, result.State, result.Plan != "", len(result.Windows), result.Issue)
	if result.State != "signedIn" || result.Plan == "" || len(result.Windows) == 0 {
		t.Fatal("expected a signed-in ChatGPT plan and at least one usage window")
	}
	for _, w := range result.Windows {
		if w.Remaining < 0 || w.Remaining > 100 {
			t.Fatal("invalid remaining percentage")
		}
	}
}
