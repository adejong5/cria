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
	"errors"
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
	return l.wait(ctx, leaveOwn)
}

// wait waits with everyone's for the turn, for a request that is through
// its person's own line. leaveOwn gives that place up: with the turn, or
// when ctx is done before it comes.
func (l *Line) wait(ctx context.Context, leaveOwn func()) (leave func(), err error) {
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

// gone takes a request out of its person's own line, and the line away
// with the last of them.
func (l *Line) gone(user int64, own *ownLine) {
	l.mu.Lock()
	own.waiting--
	if own.waiting == 0 {
		delete(l.own, user)
	}
	l.mu.Unlock()
}

// ErrOneAtATime is Hold's error for a person who has a request in the line
// already.
var ErrOneAtATime = errors.New("the person has a request in the line already")

// Place is a person's one place in a line, held before its turn is waited
// for: what is checked meanwhile holds up nobody else.
type Place struct {
	line  *Line
	leave func()
}

// Hold is for something a person does one of at a time. It takes their
// place without waiting, and fails with ErrOneAtATime when they have a
// request waiting or through already. The place is given up by Leave, or
// by what Enter returns.
func (l *Line) Hold(user int64) (*Place, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, has := l.own[user]; has {
		return nil, ErrOneAtATime
	}
	// Taken under the same lock: the person's line is theirs from here on.
	own := &ownLine{turn: make(chan struct{}, 1), waiting: 1}
	own.turn <- struct{}{}
	l.own[user] = own
	// Given up once, however often it is asked: by Leave, by what Enter returns, or both.
	return &Place{line: l, leave: sync.OnceFunc(func() {
		<-own.turn
		l.gone(user, own)
	})}, nil
}

// Enter waits for the turn, as Line.Enter does. When ctx is done before it
// comes, the place is given up.
func (p *Place) Enter(ctx context.Context) (leave func(), err error) {
	return p.line.wait(ctx, p.leave)
}

// Leave gives the place up without its turn. It does nothing for a place
// that is given up already.
func (p *Place) Leave() { p.leave() }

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
	select {
	case own.turn <- struct{}{}:
		return func() {
			<-own.turn
			l.gone(user, own)
		}, nil
	case <-ctx.Done():
		l.gone(user, own)
		return nil, ctx.Err()
	}
}
