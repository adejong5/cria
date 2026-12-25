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

package apiv2

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"code.vikunja.io/api/pkg/cria/push"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/modules/auth"
	"code.vikunja.io/api/pkg/modules/humabridge"

	"github.com/danielgtaylor/huma/v2"
)

type criaPushKeyBody struct {
	Body struct {
		Enabled    bool   `json:"enabled" doc:"Whether this server can send push notifications to browsers. False until its VAPID keys are configured."`
		PublicKey  string `json:"public_key" doc:"The VAPID public key (base64url), for PushManager.subscribe's applicationServerKey. Empty while push to browsers is off."`
		FCMProject string `json:"fcm_project" doc:"The id of the Firebase project this server pushes to the Android app through. Empty while it has none. An app built for another project can't be reached by this server."`
	}
}

// The schemas of the generated API are named after their Go types alone, and
// upstream has a Subscription already. These give Cria's their own names; the
// embedded fields show flat.
type criaPushSubscription struct {
	push.Subscription
}

type criaPushNewSubscription struct {
	push.NewSubscription
}

type criaPushNewDevice struct {
	push.NewDevice
}

type criaPushSubscribeDeviceInput struct {
	Body criaPushNewDevice
}

type criaPushDeviceCode struct {
	push.DeviceCode
}

type criaPushConfirmDeviceInput struct {
	Body criaPushDeviceCode
}

type criaPushDeviceAnswer struct {
	Body struct {
		Subscribed   bool                  `json:"subscribed" doc:"Whether the app is subscribed now. False when the server first has to see that the token is the app's own: it has sent a code to the token, to send back with the confirm route."`
		Subscription *criaPushSubscription `json:"subscription,omitempty" doc:"The subscription, when subscribed."`
	}
}

type criaPushTestResult struct {
	push.Result
}

type criaPushSubscribeInput struct {
	Body criaPushNewSubscription
}

type criaPushSubscriptionsBody struct {
	Body []criaPushSubscription
}

type criaPushSubscriptionInput struct {
	ID int64 `path:"id" doc:"The numeric id of the subscription."`
}

// criaPushSettings is both the read and the write shape. A map, so that a
// PATCH (JSON merge patch) changes one type and leaves the others.
type criaPushSettings struct {
	Types map[string]bool `json:"types" required:"true" doc:"Whether each notification type is pushed, by its name (like \"task.reminder\", \"task.comment\", \"task.assigned\"; \"task.undone.overdue\" is the overdue reminder). Reads list every type the server has. On PUT a type left out is turned on, the default."`
}

type criaPushSettingsInput struct {
	Body criaPushSettings
}

type criaSnoozeInput struct {
	TaskID int64 `path:"task" doc:"The numeric id of the task."`
	Body   struct {
		Minutes int `json:"minutes" required:"true" minimum:"1" maximum:"525600" doc:"In how many minutes to remind again. At most a year."`
	}
}

type criaSnoozeBody struct {
	Body struct {
		Reminder time.Time `json:"reminder" doc:"When the new reminder fires."`
	}
}

// RegisterCriaPushRoutes wires Cria's push notifications onto the Huma API.
func RegisterCriaPushRoutes(api huma.API) {
	tags := []string{"cria"}

	Register(api, huma.Operation{
		OperationID: "cria-push-key",
		Summary:     "Get the push key",
		Description: "Whether this server sends push notifications to browsers, with the VAPID public key a browser subscribes with, and which Firebase project it reaches the Android app through, if any.",
		Method:      http.MethodGet,
		Path:        "/push/key",
		Tags:        tags,
	}, criaPushKey)
	Register(api, huma.Operation{
		OperationID: "cria-push-subscriptions-list",
		Summary:     "List your push subscriptions",
		Description: "The browsers and Android apps that get your push notifications, the most recently used first. Never anyone else's, and not one whose login session has ended. The subscriptions' keys are not returned.",
		Method:      http.MethodGet,
		Path:        "/push/subscriptions",
		Tags:        tags,
	}, criaPushSubscriptionsList)
	Register(api, huma.Operation{
		OperationID: "cria-push-subscriptions-create",
		Summary:     "Subscribe a browser",
		Description: "Saves a browser's PushSubscription so it gets your notifications. The subscription belongs to the login session of this request and ends with it: signing out, or ending that session from another device, stops its pushes. So it needs a login session; an API token answers 403. Subscribing again with the same endpoint updates the stored subscription and returns it. You keep at most " + strconv.Itoa(push.MaxSubscriptions) + ": one more replaces the one unused the longest. Answers 503 while the server has no VAPID keys, and 409 for an endpoint someone else subscribed with other keys.",
		Method:      http.MethodPost,
		Path:        "/push/subscriptions",
		Tags:        tags,
	}, criaPushSubscribe)
	Register(api, huma.Operation{
		OperationID:   "cria-push-devices-create",
		Summary:       "Subscribe the Android app",
		Description:   "Begins subscribing the Android app with the registration token it got from Firebase Cloud Messaging. A token is one installation of the app, and saying it proves nothing, so the server sends a code to the token through Firebase (a data message of type \"cria.confirm\"), answers with subscribed false, and the app sends the code back with the confirm route. A token that is your subscription already needs no code: it is updated and returned with subscribed true, so send the token again whenever the app starts or Firebase gives it a new one. As with a browser, the subscription belongs to the login session of this request and ends with it, so an API token answers 403. Answers 503 while the server has no Firebase project (see fcm_project of the push key), 422 for a token Firebase does not know for that project, 502 when the code could not be sent, and 429 when codes are asked for too often: you get one every " + strconv.Itoa(int(push.ConfirmEvery.Seconds())) + " seconds, and a few for one token in ten minutes, and one token is sent only so many in ten minutes whoever asks. After a 429 wait ten seconds once, then ten minutes.",
		Method:        http.MethodPost,
		Path:          "/push/devices",
		Tags:          tags,
		DefaultStatus: http.StatusOK,
	}, criaPushSubscribeDevice)
	Register(api, huma.Operation{
		OperationID: "cria-push-devices-confirm",
		Summary:     "Confirm the Android app's token",
		Description: "Saves the subscription begun with the subscribe route, when the code is the one the server sent to the token and the request comes in the same login session. A token that was someone else's subscription moves to you then, as the phone did. It shows in the list of subscriptions with kind \"fcm\", its endpoint the SHA-256 (hex) of the token, and is removed like any other. A code is good once, for ten minutes; anything else answers 422.",
		Method:      http.MethodPost,
		Path:        "/push/devices/confirm",
		Tags:        tags,
	}, criaPushConfirmDevice)
	Register(api, huma.Operation{
		OperationID: "cria-push-subscriptions-delete",
		Summary:     "Unsubscribe a browser or an app",
		Description: "Removes one of your push subscriptions, for example on logout. Someone else's answers 404, like one that doesn't exist.",
		Method:      http.MethodDelete,
		Path:        "/push/subscriptions/{id}",
		Tags:        tags,
	}, criaPushUnsubscribe)
	Register(api, huma.Operation{
		OperationID:   "cria-push-test",
		Summary:       "Send yourself a test push",
		Description:   "Sends a test message (type \"cria.test\") to all of your subscriptions, waits for the push services to answer, and reports the outcome. Subscriptions a push service says are gone are deleted. Whether a type is turned off does not matter here. At most one test every " + strconv.Itoa(int(push.TestEvery.Seconds())) + " seconds: sooner answers 429.",
		Method:        http.MethodPost,
		Path:          "/push/test",
		Tags:          tags,
		DefaultStatus: http.StatusOK,
	}, criaPushTest)
	Register(api, huma.Operation{
		OperationID: "cria-push-settings-read",
		Summary:     "Get your push settings",
		Description: "Which notification types are pushed to you. Every type is on until you turn it off, including types added to the server later. The settings are yours, not a device's. The overdue reminder (\"task.undone.overdue\") is also governed by your account's own overdue-reminder setting and time of day: it is pushed when both are on, once a day at that time, as one task or a summary of several.",
		Method:      http.MethodGet,
		Path:        "/push/settings",
		Tags:        tags,
	}, criaPushSettingsRead)
	Register(api, huma.Operation{
		OperationID: "cria-push-settings-update",
		Summary:     "Set your push settings",
		Description: "Replaces your choices: a type left out is turned on. To change one type and keep the rest, use PATCH. A type the server doesn't have is refused. Turning a type off stops its pushes only; the notification still shows in the app, and mails follow their own settings.",
		Method:      http.MethodPut,
		Path:        "/push/settings",
		Tags:        tags,
	}, criaPushSettingsUpdate)
	Register(api, huma.Operation{
		OperationID: "cria-task-snooze",
		Summary:     "Snooze a task's reminder",
		Description: "Adds a reminder to the task at a fixed time, some minutes from now: what the Snooze button of a pushed reminder does. Like any reminder it goes to everyone the task reminds. Needs write access to the task.",
		Method:      http.MethodPost,
		Path:        "/tasks/{task}/snooze",
		Tags:        tags,
	}, criaTaskSnooze)
}

func init() { AddRouteRegistrar(RegisterCriaPushRoutes) }

func criaPushKey(ctx context.Context, _ *struct{}) (*criaPushKeyBody, error) {
	if _, err := criaUser(ctx); err != nil {
		return nil, err
	}
	out := &criaPushKeyBody{}
	out.Body.Enabled, out.Body.PublicKey, out.Body.FCMProject = push.WebEnabled(), push.PublicKey(), push.FCMProject()
	return out, nil
}

func criaPushSubscriptionsList(ctx context.Context, _ *struct{}) (*criaPushSubscriptionsBody, error) {
	u, err := criaUser(ctx)
	if err != nil {
		return nil, err
	}
	s := db.NewSession()
	defer s.Close()
	subs, err := push.List(s, u.ID)
	if err != nil {
		return nil, translateDomainError(err)
	}
	out := &criaPushSubscriptionsBody{Body: make([]criaPushSubscription, 0, len(subs))}
	for _, sub := range subs {
		out.Body = append(out.Body, criaPushSubscription{Subscription: sub.Shown()})
	}
	return out, nil
}

func criaPushSubscribe(ctx context.Context, in *criaPushSubscribeInput) (*singleBody[criaPushSubscription], error) {
	u, err := criaUser(ctx)
	if err != nil {
		return nil, err
	}
	sub, err := push.Subscribe(u.ID, criaPushSession(ctx), &in.Body.NewSubscription)
	if err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[criaPushSubscription]{Body: &criaPushSubscription{Subscription: sub.Shown()}}, nil
}

// criaPushSession is the login session of the request: empty for an API token.
func criaPushSession(ctx context.Context) string {
	if ec := humabridge.EchoContextFrom(ctx); ec != nil {
		return auth.SessionIDFromContext(ec)
	}
	return ""
}

func criaPushSubscribeDevice(ctx context.Context, in *criaPushSubscribeDeviceInput) (*criaPushDeviceAnswer, error) {
	u, err := criaUser(ctx)
	if err != nil {
		return nil, err
	}
	sub, pending, err := push.SubscribeDevice(ctx, u.ID, criaPushSession(ctx), &in.Body.NewDevice)
	if err != nil {
		return nil, translateDomainError(err)
	}
	out := &criaPushDeviceAnswer{}
	if !pending {
		out.Body.Subscribed = true
		out.Body.Subscription = &criaPushSubscription{Subscription: sub.Shown()}
	}
	return out, nil
}

func criaPushConfirmDevice(ctx context.Context, in *criaPushConfirmDeviceInput) (*singleBody[criaPushSubscription], error) {
	u, err := criaUser(ctx)
	if err != nil {
		return nil, err
	}
	sub, err := push.ConfirmDevice(u.ID, criaPushSession(ctx), &in.Body.DeviceCode)
	if err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[criaPushSubscription]{Body: &criaPushSubscription{Subscription: sub.Shown()}}, nil
}

func criaPushUnsubscribe(ctx context.Context, in *criaPushSubscriptionInput) (*emptyBody, error) {
	u, err := criaUser(ctx)
	if err != nil {
		return nil, err
	}
	s := db.NewSession()
	defer s.Close()
	if err := push.Unsubscribe(s, u.ID, in.ID); err != nil {
		_ = s.Rollback()
		return nil, translateDomainError(err)
	}
	if err := s.Commit(); err != nil {
		return nil, translateDomainError(err)
	}
	return &emptyBody{}, nil
}

func criaPushTest(ctx context.Context, _ *struct{}) (*singleBody[criaPushTestResult], error) {
	u, err := criaUser(ctx)
	if err != nil {
		return nil, err
	}
	result, err := push.Test(u.ID)
	if err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[criaPushTestResult]{Body: &criaPushTestResult{Result: *result}}, nil
}

func criaPushSettingsRead(ctx context.Context, _ *struct{}) (*singleBody[criaPushSettings], error) {
	u, err := criaUser(ctx)
	if err != nil {
		return nil, err
	}
	s := db.NewSession()
	defer s.Close()
	types, err := push.Settings(s, u.ID)
	if err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[criaPushSettings]{Body: &criaPushSettings{Types: types}}, nil
}

func criaPushSettingsUpdate(ctx context.Context, in *criaPushSettingsInput) (*singleBody[criaPushSettings], error) {
	u, err := criaUser(ctx)
	if err != nil {
		return nil, err
	}
	s, err := db.NewWriteSession()
	if err != nil {
		return nil, translateDomainError(err)
	}
	defer s.Close()
	if err := push.SaveSettings(s, u.ID, in.Body.Types); err != nil {
		_ = s.Rollback()
		return nil, translateDomainError(err)
	}
	types, err := push.Settings(s, u.ID)
	if err != nil {
		_ = s.Rollback()
		return nil, translateDomainError(err)
	}
	if err := s.Commit(); err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[criaPushSettings]{Body: &criaPushSettings{Types: types}}, nil
}

func criaTaskSnooze(ctx context.Context, in *criaSnoozeInput) (*criaSnoozeBody, error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	// A write session: the check and the read come before the write.
	s, err := db.NewWriteSession()
	if err != nil {
		return nil, translateDomainError(err)
	}
	defer s.Close()
	defer events.CleanupPending(s)

	can, err := (&models.Task{ID: in.TaskID}).CanUpdate(s, a)
	if err != nil {
		return nil, translateDomainError(err)
	}
	if !can {
		return nil, huma.Error403Forbidden("forbidden")
	}
	reminder, err := push.Snooze(s, a, in.TaskID, time.Duration(in.Body.Minutes)*time.Minute)
	if err != nil {
		_ = s.Rollback()
		return nil, translateDomainError(err)
	}
	if err := s.Commit(); err != nil {
		return nil, translateDomainError(err)
	}
	events.DispatchPending(ctx, s)
	out := &criaSnoozeBody{}
	out.Body.Reminder = reminder
	return out, nil
}
