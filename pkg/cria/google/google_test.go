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
	"net/http"
	"strconv"
	"strings"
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
	return f.Link(t, userID)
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

func TestLinkInApp(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	f := googletest.Start(t)
	begun, err := google.BeginInApp(me)
	require.NoError(t, err)
	state := f.Consent(t, begun.URL)
	assert.True(t, google.ForApp(state))

	inBrowser, err := google.Begin(me)
	require.NoError(t, err)
	browserState := f.Consent(t, inBrowser.URL)
	assert.False(t, google.ForApp(browserState))
	for _, bad := range []string{"", "x", "a.b", state + "A"} {
		assert.False(t, google.ForApp(bad), bad)
	}

	// Each kind is finished its own way only.
	assert.Equal(t, google.OutcomeExpired, google.Complete(ctx, state, begun.BrowserKey, "code-1", ""))
	assert.Equal(t, google.OutcomeExpired, google.CompleteInApp(ctx, me, browserState, inBrowser.BrowserKey, "code-1", ""))
	// By the one who began it, with the key.
	assert.Equal(t, google.OutcomeExpired, google.CompleteInApp(ctx, other, state, begun.BrowserKey, "code-1", ""))
	assert.Equal(t, google.OutcomeExpired, google.CompleteInApp(ctx, me, state, "", "code-1", ""))
	assert.Equal(t, google.OutcomeExpired, google.CompleteInApp(ctx, me, state, inBrowser.BrowserKey, "code-1", ""))
	assert.Zero(t, f.Exchanges, "Google wasn't asked")
	assert.Nil(t, account(t, me))

	assert.Equal(t, google.OutcomeDenied, google.CompleteInApp(ctx, me, state, begun.BrowserKey, "", "access_denied"))

	// Too late: still the app's to hear of, and the app hears that it is.
	late, err := google.AppStateFor(me, time.Now().Add(-time.Second), "key")
	require.NoError(t, err)
	assert.True(t, google.ForApp(late))
	assert.Equal(t, google.OutcomeExpired, google.CompleteInApp(ctx, me, late, "key", "code-1", ""))
	assert.Zero(t, f.Exchanges, "Google wasn't asked")

	// The stand-in holds the challenge of the consent given last.
	begun, err = google.BeginInApp(me)
	require.NoError(t, err)
	state = f.Consent(t, begun.URL)
	assert.Equal(t, google.OutcomeLinked, google.CompleteInApp(ctx, me, state, begun.BrowserKey, "code-1", ""))
	require.NotNil(t, account(t, me))
	assert.Nil(t, account(t, other))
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

func TestCalendarAPIDisabled(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	f := googletest.Start(t)
	f.Set(func(f *googletest.Fake) { f.APIDisabled = true })

	// Linking asks Google for nothing of the Calendar API that it has to have.
	require.Equal(t, google.OutcomeLinked, link(t, f, me))
	_, err := google.Calendars(ctx, me)
	require.ErrorAs(t, err, new(*google.ErrAPIDisabled), "said as what it is, not as Google being away")

	f.Set(func(f *googletest.Fake) { f.APIDisabled = false })
	_, err = google.Calendars(ctx, me)
	require.NoError(t, err)
}

func TestReasonOf(t *testing.T) {
	for body, reason := range map[string]string{
		`{"error":{"code":403,"errors":[{"reason":"accessNotConfigured"}],"status":"PERMISSION_DENIED"}}`:             "accessNotConfigured",
		`{"error":{"code":403,"details":[{"@type":"x"},{"reason":"SERVICE_DISABLED"}],"status":"PERMISSION_DENIED"}}`: "SERVICE_DISABLED",
		`{"error":{"code":429,"status":"RESOURCE_EXHAUSTED"}}`:                                                        "RESOURCE_EXHAUSTED",
		// Not a name: nothing of it is passed on.
		`{"error":{"errors":[{"reason":"someone@example.com asked\nfor this"}]}}`: "",
		`<html>Bad gateway</html>`: "",
		``:                         "",
	} {
		assert.Equal(t, reason, google.ReasonOf(strings.NewReader(body)), body)
	}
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

func at(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	require.NoError(t, err)
	return parsed
}

func TestEvents(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	f := googletest.Start(t)
	from, to := at(t, "2026-03-02T00:00:00+01:00"), at(t, "2026-03-09T00:00:00+01:00")

	_, err := google.EventsBetween(ctx, me, from, to)
	require.ErrorAs(t, err, new(*google.ErrNotLinked))

	const mine, family, holidays = "someone@example.com", "family@group.calendar.example.com", "en.example#holiday@group.v.calendar.example.com"
	f.Set(func(f *googletest.Fake) {
		f.Calendars[2].ID = holidays
		f.Events[mine] = []map[string]any{
			{"id": "dentist", "status": "confirmed", "summary": "Dentist", "location": "12 Example Street", "htmlLink": "https://calendar.example.com/event?eid=dentist",
				"start": map[string]any{"dateTime": "2026-03-03T09:30:00+01:00", "timeZone": "Europe/Berlin"},
				"end":   map[string]any{"dateTime": "2026-03-03T10:15:00+01:00", "timeZone": "Europe/Berlin"}},
			{"id": "gone", "status": "cancelled",
				"start": map[string]any{"dateTime": "2026-03-03T11:00:00+01:00"}, "end": map[string]any{"dateTime": "2026-03-03T12:00:00+01:00"}},
			{"id": "task-event", "status": "confirmed", "summary": "Water the plants",
				"start":              map[string]any{"dateTime": "2026-03-04T18:00:00+01:00"},
				"end":                map[string]any{"dateTime": "2026-03-04T18:30:00+01:00"},
				"extendedProperties": map[string]any{"private": map[string]any{google.TaskProperty: "12"}}},
			{"id": "unreadable", "status": "confirmed", "start": map[string]any{"dateTime": "soon"}, "end": map[string]any{"dateTime": "later"}},
		}
		f.Events[family] = []map[string]any{
			{"id": "call", "status": "confirmed", "summary": "Call across the ocean",
				"start": map[string]any{"dateTime": "2026-03-02T19:00:00-05:00", "timeZone": "America/New_York"},
				"end":   map[string]any{"dateTime": "2026-03-02T20:00:00-05:00", "timeZone": "America/New_York"}},
			{"id": "trip", "status": "confirmed", "summary": "Trip",
				"start": map[string]any{"date": "2026-03-06"}, "end": map[string]any{"date": "2026-03-08"}},
			{"id": "notmine", "status": "confirmed", "summary": "Someone else's property",
				"start":              map[string]any{"dateTime": "2026-03-05T08:00:00+01:00"},
				"end":                map[string]any{"dateTime": "2026-03-05T09:00:00+01:00"},
				"extendedProperties": map[string]any{"private": map[string]any{google.TaskProperty: "not a number"}}},
		}
		f.Events[holidays] = []map[string]any{
			{"id": "holiday", "status": "confirmed", "summary": "A holiday", "start": map[string]any{"date": "2026-03-05"}, "end": map[string]any{"date": "2026-03-06"}},
		}
	})
	require.Equal(t, google.OutcomeLinked, link(t, f, me))
	require.NoError(t, show(mine, family))

	t.Run("two calendars in one list, by start", func(t *testing.T) {
		f.Set(func(f *googletest.Fake) { f.PageSize = 1 })
		defer f.Set(func(f *googletest.Fake) { f.PageSize = 250 })
		got, err := google.EventsBetween(ctx, me, from, to)
		require.NoError(t, err)
		assert.Empty(t, got.Failed)

		require.Len(t, got.Calendars, 2)
		assert.Equal(t, google.Calendar{ID: mine, Name: "Mine", Color: "#9fe1e7", Primary: true, AccessRole: "owner", Shown: true}, *got.Calendars[0])
		assert.Equal(t, "#16a765", got.Calendars[1].Color)

		ids := []string{}
		for _, event := range got.Events {
			ids = append(ids, event.ID)
		}
		assert.Equal(t, []string{"call", "dentist", "task-event", "notmine", "trip"}, ids, "the cancelled one and the one without times are left out; another calendar's are not there")

		call, dentist, task, notMine, trip := got.Events[0], got.Events[1], got.Events[2], got.Events[3], got.Events[4]
		assert.Equal(t, google.Event{
			ID: "dentist", CalendarID: mine, Title: "Dentist",
			Start: dentist.Start, End: dentist.End, TimeZone: "Europe/Berlin",
			Location: "12 Example Street", Link: "https://calendar.example.com/event?eid=dentist",
		}, *dentist)
		assert.True(t, dentist.Start.Equal(at(t, "2026-03-03T08:30:00Z")))
		assert.True(t, dentist.End.Equal(at(t, "2026-03-03T09:15:00Z")))

		assert.True(t, call.Start.Equal(at(t, "2026-03-03T00:00:00Z")), "7 pm in New York is the next day's midnight UTC: %s", call.Start)
		assert.Equal(t, "America/New_York", call.TimeZone)
		assert.Equal(t, family, call.CalendarID)
		assert.False(t, call.AllDay)

		assert.True(t, trip.AllDay)
		assert.Equal(t, "2026-03-06T00:00:00Z", trip.Start.Format(time.RFC3339), "an all-day event's dates, at midnight UTC")
		assert.Equal(t, "2026-03-08T00:00:00Z", trip.End.Format(time.RFC3339), "the day after its last day, as Google has it")

		assert.EqualValues(t, 12, task.TaskID)
		assert.Zero(t, notMine.TaskID)
		assert.Zero(t, dentist.TaskID)
	})

	t.Run("Google is asked for the range, each instance on its own", func(t *testing.T) {
		google.ForgetEvents()
		_, err := google.EventsBetween(ctx, me, from, to)
		require.NoError(t, err)
		f.Set(func(f *googletest.Fake) {
			assert.Equal(t, "2026-03-01T23:00:00Z", f.LastEventQuery.Get("timeMin"))
			assert.Equal(t, "2026-03-08T23:00:00Z", f.LastEventQuery.Get("timeMax"))
			assert.Equal(t, "true", f.LastEventQuery.Get("singleEvents"))
			assert.Equal(t, "startTime", f.LastEventQuery.Get("orderBy"))
		})
	})

	t.Run("an answer is kept for a moment", func(t *testing.T) {
		google.ForgetEvents()
		_, err := google.EventsBetween(ctx, me, from, to)
		require.NoError(t, err)
		reads, lists := f.EventReads, f.Lists
		again, err := google.EventsBetween(ctx, me, from, to)
		require.NoError(t, err)
		assert.Len(t, again.Events, 5)
		assert.Equal(t, reads, f.EventReads, "from memory")
		assert.Equal(t, lists, f.Lists)

		_, err = google.EventsBetween(ctx, me, from, to.Add(time.Hour))
		require.NoError(t, err)
		assert.Equal(t, reads+2, f.EventReads, "another range is another question")

		require.NoError(t, show(mine, family, holidays))
		changed, err := google.EventsBetween(ctx, me, from, to)
		require.NoError(t, err)
		assert.Len(t, changed.Events, 6, "a new choice of calendars shows at once")
		assert.Len(t, changed.Calendars, 3)
		assert.Equal(t, holidays, changed.Events[3].CalendarID, "an id with a # in it is asked for right")
	})

	t.Run("a calendar that fails is named, and the rest is there", func(t *testing.T) {
		google.ForgetEvents()
		f.Set(func(f *googletest.Fake) { f.EventsStatus[family] = http.StatusInternalServerError })
		got, err := google.EventsBetween(ctx, me, from, to)
		require.NoError(t, err)
		require.Len(t, got.Failed, 1)
		assert.Equal(t, google.FailedCalendar{CalendarID: family, Reason: google.ReasonUnavailable}, *got.Failed[0])
		assert.Len(t, got.Events, 3, "the two other calendars' events")
		assert.Len(t, got.Calendars, 3, "the failed one is still one of the shown")

		reads := f.EventReads
		f.Set(func(f *googletest.Fake) { f.EventsStatus[family] = http.StatusNotFound })
		got, err = google.EventsBetween(ctx, me, from, to)
		require.NoError(t, err)
		assert.Greater(t, f.EventReads, reads, "an answer without a calendar Google didn't answer for is not kept")
		require.Len(t, got.Failed, 1)
		assert.Equal(t, google.ReasonNotFound, got.Failed[0].Reason)

		reads = f.EventReads
		_, err = google.EventsBetween(ctx, me, from, to)
		require.NoError(t, err)
		assert.Equal(t, reads, f.EventReads, "a calendar that is gone stays gone: that answer is kept")

		google.ForgetEvents()
		f.Set(func(f *googletest.Fake) { f.EventsStatus[family] = http.StatusTooManyRequests })
		got, err = google.EventsBetween(ctx, me, from, to)
		require.NoError(t, err)
		require.Len(t, got.Failed, 1)
		assert.Equal(t, google.ReasonUnavailable, got.Failed[0].Reason)
		reads = f.EventReads
		_, err = google.EventsBetween(ctx, me, from, to)
		require.NoError(t, err)
		assert.Equal(t, reads, f.EventReads, "Google refused: it is not asked again while the answer is kept")

		google.ForgetEvents()
		f.Set(func(f *googletest.Fake) { delete(f.EventsStatus, family) })
		got, err = google.EventsBetween(ctx, me, from, to)
		require.NoError(t, err)
		assert.Empty(t, got.Failed)
		assert.Len(t, got.Events, 6)
	})

	t.Run("a shown calendar the account no longer has", func(t *testing.T) {
		google.ForgetEvents()
		f.Set(func(f *googletest.Fake) { f.Calendars = f.Calendars[:2] })
		got, err := google.EventsBetween(ctx, me, from, to)
		require.NoError(t, err)
		require.Len(t, got.Failed, 1)
		assert.Equal(t, google.FailedCalendar{CalendarID: holidays, Reason: google.ReasonNotFound}, *got.Failed[0])
		assert.Len(t, got.Calendars, 2)
		assert.Len(t, got.Events, 5)
	})

	t.Run("ranges", func(t *testing.T) {
		for _, c := range []struct{ from, to time.Time }{
			{from, from},
			{to, from},
			{time.Time{}, to},
			{from, time.Time{}},
			{from, from.Add(google.MaxEventRange + time.Second)},
		} {
			_, err := google.EventsBetween(ctx, me, c.from, c.to)
			require.ErrorAs(t, err, new(*google.ErrInvalidRange), "%s to %s", c.from, c.to)
		}
		_, err := google.EventsBetween(ctx, me, from, from.Add(google.MaxEventRange))
		require.NoError(t, err)
	})

	t.Run("only for the user who linked", func(t *testing.T) {
		_, err := google.EventsBetween(ctx, other, from, to)
		require.ErrorAs(t, err, new(*google.ErrNotLinked))
	})

	t.Run("Google is down, or the link is gone", func(t *testing.T) {
		google.ForgetEvents()
		f.Set(func(f *googletest.Fake) { f.Down = true })
		_, err := google.EventsBetween(ctx, me, from, to)
		require.ErrorAs(t, err, new(*google.ErrUnreachable))
		f.Set(func(f *googletest.Fake) { f.Down = false })

		_, err = google.EventsBetween(ctx, me, from, to)
		require.NoError(t, err)
		require.NoError(t, google.Unlink(ctx, me))
		_, err = google.EventsBetween(ctx, me, from, to)
		require.ErrorAs(t, err, new(*google.ErrNotLinked), "nothing from memory after unlinking")
	})
}

func TestEventsLimits(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	f := googletest.Start(t)
	const mine, family = "someone@example.com", "family@group.calendar.example.com"
	from, to := at(t, "2026-03-02T00:00:00Z"), at(t, "2026-03-09T00:00:00Z")
	event := func(id string) map[string]any {
		return map[string]any{"id": id, "status": "confirmed", "summary": id,
			"start": map[string]any{"dateTime": "2026-03-03T09:00:00Z"}, "end": map[string]any{"dateTime": "2026-03-03T10:00:00Z"}}
	}
	f.Set(func(f *googletest.Fake) {
		f.Events[mine] = []map[string]any{event("mine")}
		f.Events[family] = []map[string]any{event("family")}
	})
	require.Equal(t, google.OutcomeLinked, link(t, f, me))
	require.NoError(t, show(mine, family))

	t.Run("the budgets in memory have a limit, and one in use is never dropped", func(t *testing.T) {
		google.ForgetEvents()
		t.Cleanup(google.SetReadsPerMinute(2))
		t.Cleanup(google.SetMaxKept(3, 3))
		now := time.Now()
		// Users 101 to 103 fill the memory; 101 uses its budget up.
		for _, id := range []int64{101, 101, 102, 103} {
			require.True(t, google.SpendRead(id, now))
		}
		require.False(t, google.SpendRead(101, now), "used up")

		assert.False(t, google.SpendRead(104, now.Add(time.Second)), "no room, and no budget is given up for one")
		assert.False(t, google.SpendRead(101, now.Add(time.Second)), "still used up")
		assert.True(t, google.SpendRead(102, now.Add(time.Second)), "who has a budget still spends it")

		// Budgets that have filled up again make room. User 103's has, half
		// a minute after its one read.
		later := now.Add(31 * time.Second)
		assert.True(t, google.SpendRead(104, later))
		budgets, _ := google.Kept()
		assert.Equal(t, 3, budgets, "only the one that had filled up again went")
		assert.False(t, google.SpendRead(105, later.Add(time.Millisecond)), "not looked through again right away")
		// Those in use kept what they had: one read each by now, not two.
		for _, id := range []int64{101, 102} {
			assert.True(t, google.SpendRead(id, later), "user %d", id)
			assert.False(t, google.SpendRead(id, later), "user %d", id)
		}
	})

	t.Run("someone without a link has no budget", func(t *testing.T) {
		google.ForgetEvents()
		for range 3 {
			_, err := google.EventsBetween(ctx, other, from, to)
			require.ErrorAs(t, err, new(*google.ErrNotLinked))
		}
		budgets, _ := google.Kept()
		assert.Zero(t, budgets)
	})

	t.Run("the calendar lists in memory have a limit", func(t *testing.T) {
		google.ForgetEvents()
		t.Cleanup(google.SetMaxKept(100, 0))
		lists := f.Lists
		for i := range 2 {
			_, err := google.EventsBetween(ctx, me, from.Add(time.Duration(i)*time.Hour), to)
			require.NoError(t, err)
		}
		assert.Equal(t, lists+2, f.Lists, "no room to keep it: asked for each time")
		_, kept := google.Kept()
		assert.Zero(t, kept)
	})

	t.Run("a read that panics fails alone", func(t *testing.T) {
		google.ForgetEvents()
		restore := google.PanicInReads()
		_, err := google.EventsBetween(ctx, me, from, to)
		restore()
		require.Error(t, err)
		assert.Zero(t, google.ReadsRunning(me))
		_, epochs := google.EventsMemory()
		assert.Zero(t, epochs)
		_, err = google.EventsBetween(ctx, me, from, to)
		require.NoError(t, err, "the next one reads")
	})

	t.Run("ranges within a minute are one question", func(t *testing.T) {
		_, err := google.EventsBetween(ctx, me, from, to)
		require.NoError(t, err)
		reads := f.EventReads
		_, err = google.EventsBetween(ctx, me, from.Add(20*time.Second), to.Add(-20*time.Second))
		require.NoError(t, err)
		assert.Equal(t, reads, f.EventReads, "widened to the same whole minutes, and answered from memory")
		f.Set(func(f *googletest.Fake) {
			assert.Equal(t, "2026-03-02T00:00:00Z", f.LastEventQuery.Get("timeMin"))
			assert.Equal(t, "2026-03-09T00:00:00Z", f.LastEventQuery.Get("timeMax"))
		})
	})

	t.Run("a read that began before the choice changed is not kept", func(t *testing.T) {
		google.ForgetEvents()
		hold := make(chan struct{})
		f.Set(func(f *googletest.Fake) { f.Hold = hold })
		before := make(chan *google.Events, 1)
		go func() {
			got, err := google.EventsBetween(ctx, me, from, to)
			assert.NoError(t, err)
			before <- got
		}()
		// Not just begun: Google has been asked, so the read has its calendars.
		require.Eventually(t, func() bool {
			var held int
			f.Set(func(f *googletest.Fake) { held = f.Held })
			return held > 0
		}, 5*time.Second, 5*time.Millisecond)

		require.NoError(t, show(mine), "the choice changes while Google is being asked")
		f.Set(func(f *googletest.Fake) { f.Hold = nil })
		close(hold)
		assert.Len(t, (<-before).Events, 2, "the read under way answers with what it asked for")

		after, err := google.EventsBetween(ctx, me, from, to)
		require.NoError(t, err)
		require.Len(t, after.Events, 1, "the next one is not answered from before the change")
		assert.Equal(t, mine, after.Events[0].CalendarID)
		require.NoError(t, show(mine, family))
	})

	t.Run("so many reads at once for one user, and no more", func(t *testing.T) {
		google.ForgetEvents()
		hold := make(chan struct{})
		f.Set(func(f *googletest.Fake) { f.Hold = hold })
		var wg sync.WaitGroup
		for i := range google.MaxReadsPerUser {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, err := google.EventsBetween(ctx, me, from.Add(time.Duration(i)*time.Hour), to)
				assert.NoError(t, err)
			}()
		}
		require.Eventually(t, func() bool { return google.ReadsRunning(me) == google.MaxReadsPerUser }, 5*time.Second, 5*time.Millisecond)

		_, err := google.EventsBetween(ctx, me, from, to.Add(time.Hour))
		require.ErrorAs(t, err, new(*google.ErrTooManyReads))

		f.Set(func(f *googletest.Fake) { f.Hold = nil })
		close(hold)
		wg.Wait()
		assert.Zero(t, google.ReadsRunning(me))
		_, err = google.EventsBetween(ctx, me, from, to.Add(time.Hour))
		require.NoError(t, err, "there is room again")
	})

	t.Run("so many reads in a minute for one user, and no more", func(t *testing.T) {
		google.ForgetEvents()
		t.Cleanup(google.SetReadsPerMinute(3))
		for i := range 3 {
			_, err := google.EventsBetween(ctx, me, from.Add(time.Duration(i)*time.Hour), to)
			require.NoError(t, err)
		}
		_, err := google.EventsBetween(ctx, me, from.Add(3*time.Hour), to)
		require.ErrorAs(t, err, new(*google.ErrTooManyReads))

		_, err = google.EventsBetween(ctx, me, from, to)
		require.NoError(t, err, "an answer from memory costs nothing")
		_, err = google.EventsBetween(ctx, other, from, to)
		require.ErrorAs(t, err, new(*google.ErrNotLinked), "the limit is each user's own")
	})

	t.Run("the calendar list is not asked for again with each range", func(t *testing.T) {
		google.ForgetEvents()
		lists := f.Lists
		for i := range 3 {
			_, err := google.EventsBetween(ctx, me, from.Add(time.Duration(i)*time.Hour), to)
			require.NoError(t, err)
		}
		assert.Equal(t, lists+1, f.Lists)

		// A change of the choice asks again: the list in memory is from
		// before it.
		require.NoError(t, show(mine, family))
		_, err := google.EventsBetween(ctx, me, from.Add(4*time.Hour), to)
		require.NoError(t, err)
		// One for the choice itself, one for the read.
		assert.Equal(t, lists+3, f.Lists)
	})

	t.Run("a request whose client has gone leaves, and the read goes on", func(t *testing.T) {
		google.ForgetEvents()
		hold := make(chan struct{})
		f.Set(func(f *googletest.Fake) { f.Hold = hold })
		gone, leave := context.WithCancel(ctx)
		left := make(chan error, 1)
		go func() {
			_, err := google.EventsBetween(gone, me, from, to)
			left <- err
		}()
		require.Eventually(t, func() bool { return google.ReadsRunning(me) == 1 }, 5*time.Second, 5*time.Millisecond)
		leave()
		select {
		case err := <-left:
			require.ErrorIs(t, err, context.Canceled)
		case <-time.After(5 * time.Second):
			t.Fatal("the request waited for the read")
		}
		assert.Equal(t, 1, google.ReadsRunning(me), "the read is still running")

		f.Set(func(f *googletest.Fake) { f.Hold = nil })
		close(hold)
		require.Eventually(t, func() bool { return google.ReadsRunning(me) == 0 }, 5*time.Second, 5*time.Millisecond)
		reads := f.EventReads
		got, err := google.EventsBetween(ctx, me, from, to)
		require.NoError(t, err)
		assert.NotEmpty(t, got.Events)
		assert.Equal(t, reads, f.EventReads, "its answer was kept")
	})

	t.Run("also a request that had left before its read began", func(t *testing.T) {
		google.ForgetEvents()
		hold := make(chan struct{})
		f.Set(func(f *googletest.Fake) { f.Hold = hold })
		gone, leave := context.WithCancel(ctx)
		leave()
		_, err := google.EventsBetween(gone, me, from, to)
		require.ErrorIs(t, err, context.Canceled)
		require.Eventually(t, func() bool { return google.ReadsRunning(me) == 1 }, 5*time.Second, 5*time.Millisecond)

		f.Set(func(f *googletest.Fake) { f.Hold = nil })
		close(hold)
		require.Eventually(t, func() bool { return google.ReadsRunning(me) == 0 }, 5*time.Second, 5*time.Millisecond)
		reads := f.EventReads
		got, err := google.EventsBetween(ctx, me, from, to)
		require.NoError(t, err)
		assert.NotEmpty(t, got.Events)
		assert.Equal(t, reads, f.EventReads, "its answer was kept")
		require.Eventually(t, func() bool {
			_, epochs := google.EventsMemory()
			return epochs == 0
		}, 5*time.Second, 5*time.Millisecond, "nothing is held once the read is done")
	})

	t.Run("a calendar with more events than are read says so", func(t *testing.T) {
		google.ForgetEvents()
		many := make([]map[string]any, 0, google.MaxEventsPerCalendar+1)
		for i := range google.MaxEventsPerCalendar + 1 {
			many = append(many, event("many-"+strconv.Itoa(i)))
		}
		f.Set(func(f *googletest.Fake) { f.Events[family] = many })
		got, err := google.EventsBetween(ctx, me, from, to)
		require.NoError(t, err)
		require.Len(t, got.Failed, 1)
		assert.Equal(t, google.FailedCalendar{CalendarID: family, Reason: google.ReasonTruncated}, *got.Failed[0])
		assert.Len(t, got.Events, google.MaxEventsPerCalendar+1, "what was read of it, and the other calendar's")

		reads := f.EventReads
		_, err = google.EventsBetween(ctx, me, from, to)
		require.NoError(t, err)
		assert.Equal(t, reads, f.EventReads, "kept: asking again would cut it the same")

		google.ForgetEvents()
		f.Set(func(f *googletest.Fake) { f.Events[family] = many[:google.MaxEventsPerCalendar]; f.PageSize = 100 })
		defer f.Set(func(f *googletest.Fake) { f.PageSize = 250 })
		got, err = google.EventsBetween(ctx, me, from, to)
		require.NoError(t, err)
		assert.Empty(t, got.Failed, "exactly as many as are read, over short pages, is all of them")
		assert.Len(t, got.Events, google.MaxEventsPerCalendar+1)
	})

	t.Run("an answer holds so many events, and names the calendars of the rest", func(t *testing.T) {
		google.ForgetEvents()
		defer google.SetMaxEvents(3)()
		later := func(id, start string) map[string]any {
			return map[string]any{"id": id, "status": "confirmed", "summary": id,
				"start": map[string]any{"dateTime": start}, "end": map[string]any{"dateTime": "2026-03-08T10:00:00Z"}}
		}
		f.Set(func(f *googletest.Fake) {
			f.Events[mine] = []map[string]any{event("mine"), later("mine-late", "2026-03-07T09:00:00Z")}
			f.Events[family] = []map[string]any{event("family"), later("family-1", "2026-03-04T09:00:00Z"), later("family-2", "2026-03-05T09:00:00Z"), later("family-3", "2026-03-06T09:00:00Z")}
		})
		got, err := google.EventsBetween(ctx, me, from, to)
		require.NoError(t, err)
		ids := []string{}
		for _, e := range got.Events {
			ids = append(ids, e.ID)
		}
		assert.Equal(t, []string{"family", "mine", "family-1"}, ids, "the earliest ones")
		require.Len(t, got.Failed, 2, "each calendar that lost events, once")
		assert.Equal(t, google.FailedCalendar{CalendarID: family, Reason: google.ReasonTruncated}, *got.Failed[0])
		assert.Equal(t, google.FailedCalendar{CalendarID: mine, Reason: google.ReasonTruncated}, *got.Failed[1])
	})

	t.Run("long texts are cut", func(t *testing.T) {
		google.ForgetEvents()
		long := event("long")
		long["summary"] = strings.Repeat("é", google.MaxEventText)
		long["location"] = strings.Repeat("x", google.MaxEventText+1)
		huge := event(strings.Repeat("i", google.MaxEventID+1))
		f.Set(func(f *googletest.Fake) {
			f.Events[mine] = []map[string]any{long, huge}
			f.Events[family] = nil
		})
		got, err := google.EventsBetween(ctx, me, from, to)
		require.NoError(t, err)
		require.Len(t, got.Events, 1, "an event with an id no event of Google's has is left out")
		assert.Equal(t, strings.Repeat("é", google.MaxEventText/2)+"…", got.Events[0].Title, "at a whole character")
		assert.Equal(t, strings.Repeat("x", google.MaxEventText)+"…", got.Events[0].Location)
	})

	t.Run("answers in memory are counted by size", func(t *testing.T) {
		google.ForgetEvents()
		padded := func(n int) []map[string]any {
			events := make([]map[string]any, 0, n)
			for i := range n {
				e := event("padded-" + strconv.Itoa(i))
				e["summary"] = strings.Repeat("t", google.MaxEventText)
				e["location"] = strings.Repeat("l", google.MaxEventText)
				events = append(events, e)
			}
			return events
		}
		// About 2 KB an event: 300 of them is an answer that may be kept.
		f.Set(func(f *googletest.Fake) { f.Events[mine] = padded(300); f.Events[family] = nil })
		for i := range 10 {
			_, err := google.EventsBetween(ctx, me, from.Add(time.Duration(i)*time.Hour), to)
			require.NoError(t, err)
		}
		bytes, epochs := google.EventsMemory()
		assert.Positive(t, bytes)
		assert.LessOrEqual(t, bytes, google.MaxCachedUserBytes, "one user's answers together stay under their limit")
		assert.Zero(t, epochs, "nothing is kept of a user's reads once they are done")

		reads := f.EventReads
		_, err := google.EventsBetween(ctx, me, from.Add(9*time.Hour), to)
		require.NoError(t, err)
		assert.Equal(t, reads, f.EventReads, "the latest is still there")
		_, err = google.EventsBetween(ctx, me, from, to)
		require.NoError(t, err)
		assert.Greater(t, f.EventReads, reads, "the oldest went to make room")

		// An answer that is too big on its own is not kept at all.
		google.ForgetEvents()
		f.Set(func(f *googletest.Fake) { f.Events[mine] = padded(600) })
		_, err = google.EventsBetween(ctx, me, from, to)
		require.NoError(t, err)
		bytes, _ = google.EventsMemory()
		assert.Zero(t, bytes)
		require.NoError(t, show(mine, family), "and a change of choice leaves nothing counted")
		bytes, _ = google.EventsMemory()
		assert.Zero(t, bytes)
	})

	t.Run("one user's change doesn't touch another's answers", func(t *testing.T) {
		google.ForgetEvents()
		f.Set(func(f *googletest.Fake) { f.Events[mine] = []map[string]any{event("mine")}; f.Code = "code-other" })
		require.Equal(t, google.OutcomeLinked, link(t, f, other), "another Cria user, with the same Google account")
		_, err := google.EventsBetween(ctx, me, from, to)
		require.NoError(t, err)
		reads := f.EventReads

		_, err = google.ShowCalendars(ctx, other, []string{family})
		require.NoError(t, err)
		_, err = google.EventsBetween(ctx, me, from, to)
		require.NoError(t, err)
		assert.Equal(t, reads, f.EventReads, "still from memory")

		theirs, err := google.EventsBetween(ctx, other, from, to)
		require.NoError(t, err)
		assert.Empty(t, theirs.Events, "and each user gets their own choice's events")
	})

	t.Run("a link that ends during a read fails the read", func(t *testing.T) {
		google.ForgetEvents()
		hold := make(chan struct{})
		f.Set(func(f *googletest.Fake) { f.Hold = hold })
		result := make(chan error, 1)
		go func() {
			_, err := google.EventsBetween(ctx, me, from, to)
			result <- err
		}()
		require.Eventually(t, func() bool { return google.ReadsRunning(me) == 1 }, 5*time.Second, 5*time.Millisecond)
		f.Set(func(f *googletest.Fake) {
			f.Hold = nil
			f.PageSize = 1
			f.Events[mine] = []map[string]any{event("a"), event("b")}
		})
		f.EndRefreshTokens()
		f.EndAccessTokens()
		close(hold)
		require.ErrorAs(t, <-result, new(*google.ErrNeedsRelink), "not an answer with every calendar unavailable")
		f.Set(func(f *googletest.Fake) { f.PageSize = 250; f.Code = "code-2" })
		require.Equal(t, google.OutcomeLinked, link(t, f, me))
	})

	t.Run("no more calendars shown than can be read each time", func(t *testing.T) {
		ids := []string{}
		f.Set(func(f *googletest.Fake) {
			for i := range google.MaxShownCalendars + 1 {
				id := "calendar-" + strconv.Itoa(i) + "@example.com"
				ids = append(ids, id)
				f.Calendars = append(f.Calendars, googletest.Calendar{ID: id, Summary: id, AccessRole: "reader"})
			}
		})
		require.ErrorAs(t, show(ids...), new(*google.ErrTooManyShown))
		require.NoError(t, show(ids[:google.MaxShownCalendars]...))

		// Once the answer is full, the other calendars are not read.
		google.ForgetEvents()
		defer google.SetMaxEvents(3)()
		f.Set(func(f *googletest.Fake) {
			for _, id := range ids {
				f.Events[id] = []map[string]any{event(id + "-1"), event(id + "-2"), event(id + "-3")}
			}
		})
		reads := f.EventReads
		got, err := google.EventsBetween(ctx, me, from, to)
		require.NoError(t, err)
		assert.Len(t, got.Events, 3)
		assert.Len(t, got.Failed, google.MaxShownCalendars-1, "every calendar but the one whose events are there")
		assert.Equal(t, google.CalendarsAtOnce, f.EventReads-reads, "only the first round, which filled it")
	})
}
