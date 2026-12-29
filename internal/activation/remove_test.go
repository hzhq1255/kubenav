package activation_test

import (
	"os"
	"strings"
	"testing"

	"github.com/hzhq1255/kubenav/internal/activation"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/storage"
)

func TestRemoveAdoptsExternalEdit(t *testing.T) {
	home, store := namespaceFixture(t)
	alphaData := namespaceConfig("https://a.example.invalid", "default")
	betaData := namespaceConfig("https://b.example.invalid", "ns-b")
	alpha := model.Entry{ID: strings.Repeat("8", 32), Name: "alpha", Context: "sample", Digest: storage.Digest(alphaData)}
	beta := model.Entry{ID: strings.Repeat("7", 32), Name: "beta", Context: "sample", Digest: storage.Digest(betaData)}
	applyManaged(t, store, alpha, alphaData)
	applyManaged(t, store, beta, betaData)
	environment := activation.New(home, store)
	if _, err := environment.SwitchDefault(activation.SwitchTarget{ID: beta.ID}); err != nil {
		t.Fatal(err)
	}
	edited := namespaceConfig("https://a.example.invalid", "team-a")
	if err := os.WriteFile(store.Path(alpha.ID), edited, 0600); err != nil {
		t.Fatal(err)
	}

	plan, err := environment.PlanRemoval(alpha.ID, "")
	if err != nil {
		t.Fatalf("plan err = %v; want adoption", err)
	}
	if err := plan.Commit(); err != nil {
		t.Fatalf("commit err = %v; want deletion", err)
	}
	if _, err := os.Stat(store.Path(alpha.ID)); !os.IsNotExist(err) {
		t.Fatalf("alpha file still exists: %v", err)
	}
	if err := store.InTransaction(func(tx storage.Transaction) error {
		entries, err := tx.List()
		if err != nil {
			return err
		}
		if len(entries) != 1 || entries[0].ID != beta.ID {
			return os.ErrInvalid
		}
		return nil
	}); err != nil {
		t.Fatalf("删除后目录不正确: %v", err)
	}
}
