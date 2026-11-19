package app_test

import (
	"testing"

	"slate/internal/features/users"
)

func TestUserIdentities(t *testing.T) {
	e := newEnv(t)
	repo := users.NewRepository(e.app.DB)
	ida := &users.User{Email: e.email("ida"), Name: "Ida"}
	if err := repo.Create(ida); err != nil {
		t.Fatal(err)
	}
	sam := &users.User{Email: e.email("sam"), Name: "Sam"}
	if err := repo.Create(sam); err != nil {
		t.Fatal(err)
	}
	slackID := "U" + e.run

	if err := repo.SetIdentity(ida.ID, users.ProviderSlack, slackID, true); err != nil {
		t.Fatalf("link: %v", err)
	}
	got, err := repo.UserByIdentity(users.ProviderSlack, slackID)
	if err != nil || got.ID != ida.ID {
		t.Fatalf("lookup should find Ida: %v %v", got, err)
	}
	// Linking again replaces the earlier link for that provider.
	if err := repo.SetIdentity(ida.ID, users.ProviderSlack, slackID+"b", false); err != nil {
		t.Fatalf("relink: %v", err)
	}
	if _, err := repo.UserByIdentity(users.ProviderSlack, slackID); err == nil {
		t.Fatal("the old id should no longer resolve")
	}
	// A provider id can belong to only one person.
	if err := repo.SetIdentity(sam.ID, users.ProviderSlack, slackID+"b", true); err == nil {
		t.Fatal("linking the same Slack id to a second person should fail")
	}
}
