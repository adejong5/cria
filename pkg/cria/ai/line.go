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

package ai

import (
	"context"
	"sync"
)

// Line is the waiting line for something that does one thing at a time: a
// model, a speech-to-text server. One person's requests wait for each
// other first, and only one of them waits with everyone's: a person has
// one place in the line however much they ask at once.
type Line struct {
	// The one at a time.
	turn chan struct{}

	mu sync.Mutex
	// The people's own lines, for as long as they have something in them.
	own map[int64]*ownLine
}

type ownLine struct {
	turn    chan struct{}
	waiting int
}

// NewLine makes a line that lets one through at a time.
func NewLine() *Line {
	return &Line{turn: make(chan struct{}, 1), own: map[int64]*ownLine{}}
}

// Enter waits for the turn of a person's request (user 0: the server's
// own, which has no line of its own), and returns what lets the next one
// go. When ctx is done before the turn comes, the error is ctx's.
func (l *Line) Enter(ctx context.Context, user int64) (leave func(), err error) {
	leaveOwn := func() {}
	if user != 0 {
		if leaveOwn, err = l.enterOwn(ctx, user); err != nil {
			return nil, err
		}
	}
	select {
	case l.turn <- struct{}{}:
		return func() {
			<-l.turn
			leaveOwn()
		}, nil
	case <-ctx.Done():
		leaveOwn()
		return nil, ctx.Err()
	}
}

// enterOwn waits in a person's own line until their request before this
// one is through.
func (l *Line) enterOwn(ctx context.Context, user int64) (leave func(), err error) {
	l.mu.Lock()
	own, ok := l.own[user]
	if !ok {
		own = &ownLine{turn: make(chan struct{}, 1)}
		l.own[user] = own
	}
	own.waiting++
	l.mu.Unlock()
	left := func() {
		l.mu.Lock()
		own.waiting--
		if own.waiting == 0 {
			delete(l.own, user)
		}
		l.mu.Unlock()
	}
	select {
	case own.turn <- struct{}{}:
		return func() {
			<-own.turn
			left()
		}, nil
	case <-ctx.Done():
		left()
		return nil, ctx.Err()
	}
}
