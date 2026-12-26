package repository

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"tgbot-skeleton/internal/models"
	"tgbot-skeleton/internal/testutil"

	"go.uber.org/zap"
)

func TestGoogleIdentityPreservesAccount(t *testing.T) {
	db := testutil.SetupTestDB(t)
	r := NewUserRepository(db, zap.NewNop())
	ctx := t.Context()
	member, err := r.GetOrCreateUser(223344)
	if err != nil {
		t.Fatal(err)
	}
	const settings = `{"current_course_code":"es_ru","notification_frequency":"never"}`
	if err := r.UpdateUserSettings(member.ID, settings); err != nil {
		t.Fatal(err)
	}
	if err := r.UpdateSubscriptionTier(member.ID, models.TierPro); err != nil {
		t.Fatal(err)
	}
	access := NewUserAccessCategoryRepository(db, zap.NewNop())
	category, err := access.CreateCategory(&models.UserAccessCategory{Name: "curators"})
	if err != nil {
		t.Fatal(err)
	}
	if err := access.SetCategoryPermissions(category, []string{"words.read_all"}); err != nil {
		t.Fatal(err)
	}
	if err := access.SetUserCategories(member.ID, []int64{category}); err != nil {
		t.Fatal(err)
	}
	if email, err := r.GoogleEmail(ctx, member.ID); err != nil || email != "" {
		t.Fatal("unexpected Google identity")
	}
	if found, err := r.GetUserByGoogleSub(ctx, "unassigned"); err != nil || found != nil {
		t.Fatal("expected a missing identity")
	}

	const address = "changed@example.test"
	for _, email := range []string{"first@example.test", address, address} {
		if err := r.LinkGoogle(ctx, member.ID, "member", email); err != nil {
			t.Fatal(err)
		}
	}
	found, err := r.GetUserByGoogleSub(ctx, "member")
	if err != nil || found == nil || found.ID != member.ID || found.TelegramID != member.TelegramID ||
		found.SubscriptionTier != models.TierPro || found.SettingsJSON != settings {
		t.Fatal("linking changed the original account")
	}
	if perms, err := access.GetUserPermissions(found.ID); err != nil || len(perms) != 1 || perms[0] != "words.read_all" {
		t.Fatal("category permissions were lost")
	}

	// Email reuse cannot claim an account or inherit its entitlements.
	other, err := r.CreateGoogleUser(ctx, "another", address)
	if err != nil || other == nil || other.ID == member.ID || other.TelegramID != 0 || other.SubscriptionTier != models.TierFree {
		t.Fatalf("Google-only registration: %v", err)
	}
	if same, err := r.CreateGoogleUser(ctx, "member", "unexpected@example.test"); !errors.Is(err, ErrIdentityConflict) || same != nil {
		t.Fatal("duplicate registration succeeded")
	}
	for _, err := range []error{
		r.LinkGoogle(ctx, member.ID, "another", address),
		r.LinkGoogle(ctx, member.ID, "unused", address),
		r.LinkTelegram(ctx, other.ID, member.TelegramID, "newname"),
		r.LinkTelegram(ctx, member.ID, 998877, "newname"),
	} {
		if !errors.Is(err, ErrIdentityConflict) {
			t.Fatalf("expected identity conflict, got %v", err)
		}
	}
	if email, err := r.GoogleEmail(ctx, member.ID); err != nil || email != address {
		t.Fatal("duplicate registration modified the email")
	}
	if all, err := r.GetAllUsers(); err != nil || len(all) != 2 || all[1].TelegramID != 0 {
		t.Fatal("mixed account list is incomplete")
	}
	if err := r.LinkTelegram(ctx, other.ID, 0, ""); err == nil {
		t.Fatal("zero is not a valid Telegram identity")
	}
	for _, username := range []string{"", "renamed", "renamed"} {
		if err := r.LinkTelegram(ctx, other.ID, 998877, username); err != nil {
			t.Fatal(err)
		}
	}
	if linked, err := r.GetOrCreateUser(998877); err != nil || linked == nil || linked.ID != other.ID || linked.TelegramUsername != "renamed" {
		t.Fatal("Telegram login changed the owner")
	}
}

func TestGoogleIdentityConcurrentClaims(t *testing.T) {
	db := testutil.SetupTestDB(t)
	r := NewUserRepository(db, zap.NewNop())
	ctx := t.Context()
	// Each race must have exactly one winner. The others must not expose owner data.
	race := func(claim func(int) error) {
		t.Helper()
		var group sync.WaitGroup
		results := make(chan error, 8)
		for index := range cap(results) {
			group.Go(func() { results <- claim(index) })
		}
		group.Wait()
		close(results)
		winners := 0
		for err := range results {
			if err == nil {
				winners++
			} else if !errors.Is(err, ErrIdentityConflict) {
				t.Fatal(err)
			}
		}
		if winners != 1 {
			t.Fatalf("got %d successful claims", winners)
		}
	}

	race(func(index int) error {
		_, err := r.CreateGoogleUser(ctx, "same", fmt.Sprintf("%d@example.test", index))
		return err
	})
	accounts := make([]int64, 8)
	for i := range accounts {
		u, err := r.CreateGoogleUser(ctx, fmt.Sprintf("google-%d", i), "email@example.test")
		if err != nil {
			t.Fatal(err)
		}
		accounts[i] = u.ID
	}
	race(func(index int) error { return r.LinkTelegram(ctx, accounts[index], 12345, "") })
	telegram, err := r.GetOrCreateUser(54321)
	if err != nil {
		t.Fatal(err)
	}
	race(func(index int) error {
		return r.LinkGoogle(ctx, telegram.ID, fmt.Sprintf("claim-%d", index), "email@example.test")
	})
	free, err := r.GetOrCreateUser(55555)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.LinkGoogle(ctx, free.ID, "same", "email@example.test"); !errors.Is(err, ErrIdentityConflict) {
		t.Fatal("another user claimed a Google subject already in use")
	}
}

func TestGoogleIdentityOTPScope(t *testing.T) {
	db := testutil.SetupTestDB(t)
	r := NewUserRepository(db, zap.NewNop())
	otp := NewWebOTPRepository(db, zap.NewNop())
	member, err := r.CreateGoogleUser(t.Context(), "member", "member@example.test")
	if err != nil {
		t.Fatal(err)
	}
	if code, _, err := otp.GenerateOTP(member.ID, time.Minute); err == nil || code != "" {
		t.Fatal("generated a Telegram code for an unlinked Google account")
	}
	if err := r.LinkTelegram(t.Context(), member.ID, 12345, ""); err != nil {
		t.Fatal(err)
	}
	code, _, err := otp.GenerateOTP(member.ID, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 8)
	for range cap(results) {
		go func() { _, err := otp.ValidateOTP(member.ID, code); results <- err }()
	}
	winners := 0
	for range cap(results) {
		if <-results == nil {
			winners++
		}
	}
	if winners != 1 {
		t.Fatalf("got %d OTP redemptions", winners)
	}
}
