// Cria: Built on Vikunja.
// Copyright 2026-present Cria contributors. All rights reserved.
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package google_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/cria/criatest"
	"code.vikunja.io/api/pkg/cria/google"
	"code.vikunja.io/api/pkg/cria/google/googletest"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"xorm.io/xorm/schemas"
)

func TestMain(m *testing.M) { criatest.Main(m) }

// Users from the fixtures.
const (
	me    = int64(1)
	other = int64(2)
)

var ctx = context.Background()

// link takes the user through a whole linking with the stand-in.
func link(t *testing.T, f *googletest.Fake, userID int64) google.Outcome {
	t.Helper()
	begun, err := google.Begin(userID)
	require.NoError(t, err)
	state := f.Consent(t, begun.URL)
	var code string
	f.Set(func(f *googletest.Fake) { code = f.Code })
	return google.Complete(ctx, state, begun.BrowserKey, code, "")
}

func account(t *testing.T, userID int64) *google.Account {
	t.Helper()
	s := db.NewSession()
	defer s.Close()
	a := &google.Account{}
	has, err := s.Where("user_id = ?", userID).Get(a)
	require.NoError(t, err)
	if !has {
		return nil
	}
	return a
}

func status(t *testing.T, userID int64) *google.Status {
	t.Helper()
	s := db.NewSession()
	defer s.Close()
	st, err := google.StatusOf(s, userID)
	require.NoError(t, err)
	return st
}

// show chooses the calendars the user "me" shows.
func show(ids ...string) error {
	_, err := google.ShowCalendars(ctx, me, ids)
	return err
}

// shown is what the user "me" chose to show.
func shown(t *testing.T) []string {
	t.Helper()
	calendars, err := google.Calendars(ctx, me)
	require.NoError(t, err)
	ids := []string{}
	for _, c := range calendars {
		if c.Shown {
			ids = append(ids, c.ID)
		}
	}
	return ids
}

func TestEnabled(t *testing.T) {
	googletest.Start(t)
	assert.True(t, google.Enabled())

	for _, c := range []struct {
		key   config.Key
		value string
	}{
		{"cria.google.clientid", ""},
		{"cria.google.clientsecret", " "},
		{"cria.google.encryptionkey", ""},
		{"cria.google.encryptionkey", "not base64!"},
		{"cria.google.encryptionkey", "dG9vIHNob3J0"},
		{config.ServicePublicURL, ""},
	} {
		old := c.key.GetString()
		c.key.Set(c.value)
		assert.False(t, google.Enabled(), "%s = %q", c.key, c.value)
		_, err := google.Begin(me)
		require.ErrorAs(t, err, new(*google.ErrNotConfigured))
		c.key.Set(old)
	}
	assert.True(t, google.Enabled())
}

func TestSealing(t *testing.T) {
	googletest.Start(t)
	sealed, err := google.Seal(me, "the refresh token")
	require.NoError(t, err)
	assert.NotContains(t, sealed, "refresh")

	again, err := google.Seal(me, "the refresh token")
	require.NoError(t, err)
	assert.NotEqual(t, sealed, again, "a new nonce each time")

	plain, err := google.Open(me, sealed)
	require.NoError(t, err)
	assert.Equal(t, "the refresh token", plain)

	_, err = google.Open(other, sealed)
	require.Error(t, err, "a token moved to another user's row doesn't open")

	_, err = google.Open(me, sealed[:len(sealed)-2]+"AA")
	require.Error(t, err, "nor a changed one")

	config.Key("cria.google.encryptionkey").Set("MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=")
	_, err = google.Open(me, sealed)
	require.Error(t, err, "nor one sealed with another key")
}

func TestLink(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	f := googletest.Start(t)

	before := status(t, me)
	assert.True(t, before.Configured)
	assert.False(t, before.Linked)
	assert.Empty(t, before.Scopes)

	require.Equal(t, google.OutcomeLinked, link(t, f, me))

	a := account(t, me)
	require.NotNil(t, a)
	assert.Equal(t, "1001", a.Subject)
	assert.Equal(t, "someone@example.com", a.Email)
	assert.NotContains(t, a.RefreshToken, "refresh-", "the token is stored sealed")
	token, err := google.Open(me, a.RefreshToken)
	require.NoError(t, err)
	assert.Equal(t, "refresh-1", token)

	after := status(t, me)
	assert.True(t, after.Linked)
	assert.False(t, after.NeedsRelink)
	assert.Equal(t, "someone@example.com", after.Email)
	assert.Contains(t, after.Scopes, google.ScopeEvents)
	assert.WithinDuration(t, time.Now(), after.LinkedAt, time.Minute)

	assert.Equal(t, []string{"someone@example.com"}, shown(t), "the account's own calendar is shown to begin with")
	assert.False(t, status(t, other).Linked, "nobody else is linked")
	assert.Empty(t, f.Revoked)
}

func TestLinkRefused(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	f := googletest.Start(t)
	begun, err := google.Begin(me)
	require.NoError(t, err)
	state := f.Consent(t, begun.URL)

	t.Run("in another browser", func(t *testing.T) {
		assert.Equal(t, google.OutcomeExpired, google.Complete(ctx, state, "", "code-1", ""))
		assert.Equal(t, google.OutcomeExpired, google.Complete(ctx, state, "another browser's key", "code-1", ""))
	})
	t.Run("a state that was changed, or isn't one", func(t *testing.T) {
		for _, bad := range []string{"", "x", "a.b", state + "A", "A" + state, state[:len(state)-1]} {
			assert.Equal(t, google.OutcomeExpired, google.Complete(ctx, bad, begun.BrowserKey, "code-1", ""), bad)
		}
	})
	t.Run("too late", func(t *testing.T) {
		late, err := google.StateFor(me, time.Now().Add(-time.Second), "key")
		require.NoError(t, err)
		assert.Equal(t, google.OutcomeExpired, google.Complete(ctx, late, "key", "code-1", ""))
		inTime, err := google.StateFor(me, time.Now().Add(time.Minute), "key")
		require.NoError(t, err)
		assert.Equal(t, google.OutcomeFailed, google.Complete(ctx, inTime, "key", "not the code", ""), "in time, the code is tried")
	})
	t.Run("the user says no", func(t *testing.T) {
		assert.Equal(t, google.OutcomeDenied, google.Complete(ctx, state, begun.BrowserKey, "", "access_denied"))
		assert.Equal(t, google.OutcomeFailed, google.Complete(ctx, state, begun.BrowserKey, "", "server_error"))
	})
	assert.Zero(t, f.Exchanges-1, "only the try in time reached Google")
	assert.Nil(t, account(t, me))

	t.Run("a permission left out", func(t *testing.T) {
		f.Set(func(f *googletest.Fake) { f.Scopes = "openid " + google.ScopeEvents })
		assert.Equal(t, google.OutcomeScopes, link(t, f, me))
		assert.Nil(t, account(t, me))
		assert.Equal(t, []string{"refresh-1"}, f.Revoked, "what Google handed out is given back")
	})
	t.Run("no refresh token", func(t *testing.T) {
		f.Set(func(f *googletest.Fake) {
			f.Scopes = google.ScopeEvents + " " + google.ScopeCalendarList
			f.NoRefreshToken = true
			f.Code = "code-2"
		})
		assert.Equal(t, google.OutcomeFailed, link(t, f, me))
		assert.Nil(t, account(t, me))
	})
	t.Run("a user who doesn't exist", func(t *testing.T) {
		f.Set(func(f *googletest.Fake) { f.NoRefreshToken = false; f.Code = "code-3" })
		assert.Equal(t, google.OutcomeFailed, link(t, f, 999_999))
		assert.Nil(t, account(t, 999_999))
	})
	t.Run("while the server is not set up", func(t *testing.T) {
		config.Key("cria.google.clientid").Set("")
		defer config.Key("cria.google.clientid").Set("client-id")
		assert.Equal(t, google.OutcomeFailed, google.Complete(ctx, state, begun.BrowserKey, "code-1", ""))
	})
}

func TestLinkAgain(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	f := googletest.Start(t)
	require.Equal(t, google.OutcomeLinked, link(t, f, me))
	require.NoError(t, show("family@group.calendar.example.com"))

	t.Run("the same account keeps its choice, and its old token is left alone", func(t *testing.T) {
		f.Set(func(f *googletest.Fake) { f.Code = "code-2" })
		require.Equal(t, google.OutcomeLinked, link(t, f, me))
		assert.Empty(t, f.Revoked, "revoking the old token would end the new one")
		assert.Equal(t, []string{"family@group.calendar.example.com"}, shown(t))
		token, err := google.Open(me, account(t, me).RefreshToken)
		require.NoError(t, err)
		assert.Equal(t, "refresh-3", token)
	})
	t.Run("a failed try with the same account leaves the link working", func(t *testing.T) {
		f.Set(func(f *googletest.Fake) { f.Code = "code-2b"; f.Scopes = "openid " + google.ScopeEvents })
		assert.Equal(t, google.OutcomeScopes, link(t, f, me))
		assert.Empty(t, f.Revoked, "revoking the try's token would end the link too")
		google.ForgetAccessTokens()
		assert.Equal(t, []string{"family@group.calendar.example.com"}, shown(t), "Google still answers for the link")
		assert.False(t, status(t, me).NeedsRelink)
	})
	t.Run("a failed try with another account is given back", func(t *testing.T) {
		f.Set(func(f *googletest.Fake) { f.Code = "code-2c"; f.Subject = "2002" })
		assert.Equal(t, google.OutcomeScopes, link(t, f, me))
		assert.Len(t, f.Revoked, 1)
		google.ForgetAccessTokens()
		assert.Equal(t, []string{"family@group.calendar.example.com"}, shown(t), "the link is another account's, and works")
		f.Set(func(f *googletest.Fake) {
			f.Revoked = nil
			f.Subject = "1001"
			f.Scopes = google.ScopeEvents + " " + google.ScopeCalendarList
		})
	})
	t.Run("another account starts over, and the old one is revoked", func(t *testing.T) {
		f.Set(func(f *googletest.Fake) {
			f.Code = "code-3"
			f.Subject, f.Email = "2002", "else@example.com"
			f.Calendars = []googletest.Calendar{{ID: "else@example.com", Summary: "Else", Primary: true, AccessRole: "owner"}}
		})
		require.Equal(t, google.OutcomeLinked, link(t, f, me))
		require.Len(t, f.Revoked, 1)
		assert.Equal(t, "refresh-3", f.Revoked[0], "the token of the account linked before")
		assert.Equal(t, "else@example.com", status(t, me).Email)
	})
}

func TestCalendars(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	f := googletest.Start(t)

	_, err := google.Calendars(ctx, me)
	require.ErrorAs(t, err, new(*google.ErrNotLinked))
	require.ErrorAs(t, show(), new(*google.ErrNotLinked))

	require.Equal(t, google.OutcomeLinked, link(t, f, me))

	t.Run("the primary one first, then Google's order, over pages", func(t *testing.T) {
		f.Set(func(f *googletest.Fake) { f.PageSize = 1 })
		defer f.Set(func(f *googletest.Fake) { f.PageSize = 250 })
		calendars, err := google.Calendars(ctx, me)
		require.NoError(t, err)
		require.Len(t, calendars, 3)
		assert.Equal(t, google.Calendar{ID: "someone@example.com", Name: "Mine", Color: "#9fe1e7", Primary: true, AccessRole: "owner", Shown: true}, *calendars[0])
		assert.Equal(t, google.Calendar{ID: "family@group.calendar.example.com", Name: "Family", Color: "#16a765", AccessRole: "writer"}, *calendars[1])
		assert.Equal(t, "Holidays", calendars[2].Name)
	})
	t.Run("a choice replaces the one before", func(t *testing.T) {
		chosen, err := google.ShowCalendars(ctx, me, []string{"holidays@group.calendar.example.com", "family@group.calendar.example.com", "family@group.calendar.example.com"})
		require.NoError(t, err)
		require.Len(t, chosen, 3, "the whole list comes back")
		assert.Equal(t, []bool{false, true, true}, []bool{chosen[0].Shown, chosen[1].Shown, chosen[2].Shown})
		lists := f.Lists
		_, err = google.ShowCalendars(ctx, me, []string{"holidays@group.calendar.example.com", "family@group.calendar.example.com"})
		require.NoError(t, err)
		assert.Equal(t, lists+1, f.Lists, "Google is asked once for a choice")
		assert.Equal(t, []string{"family@group.calendar.example.com", "holidays@group.calendar.example.com"}, shown(t))
		require.NoError(t, show())
		assert.Empty(t, shown(t))
	})
	t.Run("only the account's calendars", func(t *testing.T) {
		require.NoError(t, show("someone@example.com"))
		err := show("family@group.calendar.example.com", "stranger@example.com")
		require.ErrorAs(t, err, new(*google.ErrUnknownCalendar))
		assert.Equal(t, []string{"someone@example.com"}, shown(t), "nothing changed")
	})
	t.Run("the access token is kept in memory, and renewed when it ends", func(t *testing.T) {
		refreshes := f.Refreshes
		_, err := google.Calendars(ctx, me)
		require.NoError(t, err)
		assert.Equal(t, refreshes, f.Refreshes, "the one from linking still serves")

		f.EndAccessTokens()
		_, err = google.Calendars(ctx, me)
		require.NoError(t, err, "refused once, then a new token")
		assert.Equal(t, refreshes+1, f.Refreshes)

		google.ForgetAccessTokens()
		_, err = google.Calendars(ctx, me)
		require.NoError(t, err, "after a restart, from the stored token")
		assert.Equal(t, refreshes+2, f.Refreshes)
	})
	t.Run("Google is down", func(t *testing.T) {
		f.Set(func(f *googletest.Fake) { f.Down = true })
		defer f.Set(func(f *googletest.Fake) { f.Down = false })
		_, err := google.Calendars(ctx, me)
		require.ErrorAs(t, err, new(*google.ErrUnreachable))
		google.ForgetAccessTokens()
		_, err = google.Calendars(ctx, me)
		require.ErrorAs(t, err, new(*google.ErrUnreachable))
		assert.False(t, status(t, me).NeedsRelink, "an outage is not the link's fault")
	})
	t.Run("the user removed the access at Google", func(t *testing.T) {
		f.EndRefreshTokens()
		f.EndAccessTokens()
		_, err := google.Calendars(ctx, me)
		require.ErrorAs(t, err, new(*google.ErrNeedsRelink))
		assert.True(t, status(t, me).NeedsRelink)
		assert.True(t, status(t, me).Linked)

		refreshes := f.Refreshes
		_, err = google.Calendars(ctx, me)
		require.ErrorAs(t, err, new(*google.ErrNeedsRelink))
		assert.Equal(t, refreshes, f.Refreshes, "Google is not asked again")

		f.Set(func(f *googletest.Fake) { f.Code = "code-2" })
		require.Equal(t, google.OutcomeLinked, link(t, f, me))
		assert.False(t, status(t, me).NeedsRelink)
		assert.Equal(t, []string{"someone@example.com"}, shown(t), "linking the same account again keeps the choice")
	})
	t.Run("a refusal of an earlier link doesn't end the one made since", func(t *testing.T) {
		expired, err := google.Expire(me, "v1:the-token-of-the-link-before")
		require.NoError(t, err)
		assert.False(t, expired)
		assert.False(t, status(t, me).NeedsRelink)
		refreshes := f.Refreshes
		_, err = google.Calendars(ctx, me)
		require.NoError(t, err)
		assert.Equal(t, refreshes, f.Refreshes, "the access token in memory was kept")
	})
	t.Run("the server's key changed", func(t *testing.T) {
		google.ForgetAccessTokens()
		key := config.Key("cria.google.encryptionkey")
		old := key.GetString()
		key.Set("MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=")
		defer key.Set(old)
		_, err := google.Calendars(ctx, me)
		require.ErrorAs(t, err, new(*google.ErrNeedsRelink))
	})
}

func TestUnlink(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	f := googletest.Start(t)

	require.NoError(t, google.Unlink(ctx, me), "nothing linked, nothing to do")

	require.Equal(t, google.OutcomeLinked, link(t, f, me))

	t.Run("not while Google can't be reached", func(t *testing.T) {
		f.Set(func(f *googletest.Fake) { f.Down = true })
		defer f.Set(func(f *googletest.Fake) { f.Down = false })
		require.ErrorAs(t, google.Unlink(ctx, me), new(*google.ErrUnreachable))
		assert.NotNil(t, account(t, me), "the link stays, with the token to revoke")
	})
	t.Run("revokes at Google and removes everything", func(t *testing.T) {
		require.NoError(t, google.Unlink(ctx, me))
		assert.Equal(t, []string{"refresh-1"}, f.Revoked)
		assert.Nil(t, account(t, me))
		assert.False(t, status(t, me).Linked)
		s := db.NewSession()
		defer s.Close()
		left, err := s.Count(&google.ShownCalendar{})
		require.NoError(t, err)
		assert.Zero(t, left)
		_, err = google.Calendars(ctx, me)
		require.ErrorAs(t, err, new(*google.ErrNotLinked), "the access token in memory went too")
	})
	t.Run("a link made while unlinking stays", func(t *testing.T) {
		f.Set(func(f *googletest.Fake) { f.Code = "code-1b" })
		require.Equal(t, google.OutcomeLinked, link(t, f, me))
		old := account(t, me).RefreshToken
		f.Set(func(f *googletest.Fake) { f.Code = "code-1c" })
		require.Equal(t, google.OutcomeLinked, link(t, f, me))

		require.NoError(t, google.Forget(me, old), "the end of an unlink that read the earlier link")
		assert.NotNil(t, account(t, me), "its token was not revoked, so it is not forgotten")
		assert.Equal(t, []string{"someone@example.com"}, shown(t))
		require.NoError(t, google.Unlink(ctx, me))
	})
	t.Run("a link Google dropped already goes even while Google is down", func(t *testing.T) {
		f.Set(func(f *googletest.Fake) { f.Code = "code-2" })
		require.Equal(t, google.OutcomeLinked, link(t, f, me))
		f.EndRefreshTokens()
		f.EndAccessTokens()
		_, err := google.Calendars(ctx, me)
		require.ErrorAs(t, err, new(*google.ErrNeedsRelink))
		f.Set(func(f *googletest.Fake) { f.Down = true })
		require.NoError(t, google.Unlink(ctx, me))
		assert.Nil(t, account(t, me))
	})
}

// A deleted user's link goes with them, and Google is told.
func TestUserDeleted(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	f := googletest.Start(t)
	require.Equal(t, google.OutcomeLinked, link(t, f, me))
	f.Set(func(f *googletest.Fake) { f.Code = "code-2" })
	require.Equal(t, google.OutcomeLinked, link(t, f, other))

	theirs, err := google.Open(other, account(t, other).RefreshToken)
	require.NoError(t, err)

	t.Run("not when the deletion is undone", func(t *testing.T) {
		s := db.NewSession()
		defer s.Close()
		require.NoError(t, models.DeleteUser(s, &user.User{ID: other}))
		require.NoError(t, s.Rollback())
		events.CleanupPending(s)
		assert.NotNil(t, account(t, other))
		time.Sleep(50 * time.Millisecond)
		f.Set(func(f *googletest.Fake) {
			assert.Empty(t, f.Revoked, "Google hears nothing of a deletion that didn't happen")
		})
	})

	s := db.NewSession()
	require.NoError(t, models.DeleteUser(s, &user.User{ID: other}))
	require.NoError(t, s.Commit())
	events.DispatchPending(ctx, s)
	s.Close()

	assert.Nil(t, account(t, other))
	s = db.NewSession()
	left, err := s.Where("user_id = ?", other).Count(&google.ShownCalendar{})
	s.Close()
	require.NoError(t, err)
	assert.Zero(t, left)
	require.Eventually(t, func() bool {
		var revoked []string
		f.Set(func(f *googletest.Fake) { revoked = append(revoked, f.Revoked...) })
		return len(revoked) == 1 && revoked[0] == theirs
	}, 5*time.Second, 10*time.Millisecond)

	assert.NotNil(t, account(t, me), "someone else keeps their link")
	s = db.NewSession()
	left, err = s.Where("user_id = ?", me).Count(&google.ShownCalendar{})
	s.Close()
	require.NoError(t, err)
	assert.EqualValues(t, 1, left)
}

// Two choices of calendars at once both work, and one of them stands.
func TestShowCalendarsTwiceAtOnce(t *testing.T) {
	if db.Type() == schemas.SQLITE {
		t.Skip("needs a database that takes two writers: the tests' in-memory SQLite refuses the second, where a real one waits")
	}
	db.LoadAndAssertFixtures(t)
	f := googletest.Start(t)
	require.Equal(t, google.OutcomeLinked, link(t, f, me))

	choices := [][]string{
		{"family@group.calendar.example.com", "someone@example.com"},
		{"family@group.calendar.example.com", "holidays@group.calendar.example.com"},
		{"family@group.calendar.example.com", "someone@example.com"},
		{"family@group.calendar.example.com", "holidays@group.calendar.example.com"},
	}
	errs := make([]error, len(choices))
	var wg sync.WaitGroup
	for i := range choices {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = show(choices[i]...)
		}()
	}
	wg.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}
	now := shown(t)
	require.Len(t, now, 2)
	assert.Contains(t, now, "family@group.calendar.example.com")
}
