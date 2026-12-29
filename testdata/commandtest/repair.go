package commandtest

import (
	"strings"
	"testing"
)

const RepairName = "研发e\u0301[red]"
const RepairToken = "synthetic-new-secret"

func AssertRepairRedacted(t *testing.T, output string) {
	t.Helper()
	for _, secret := range []string{"synthetic-original-secret", RepairToken, "synthetic-path-secret",
		"synthetic-query-secret", "synthetic-error-secret", "apiVersion:", "contexts:", "\x1b[31m"} {
		if strings.Contains(output, secret) {
			t.Fatal("repair exposed synthetic credentials, YAML or terminal control characters")
		}
	}
}
