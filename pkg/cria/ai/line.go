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
	"time"
)

// Line is the waiting line for something that does one thing at a time: a
// model, a speech-to-text server. One person's requests wait for each
// other first, and only one of them waits with everyone's: a person has
// one place in the line however much they ask at once.
//
// Work nobody waits for (EnterQuiet) gets the turn only when no person has
// asked for a while, and gives it up as soon as one does.
type Line struct {
	// The one at a time.
	turn chan struct{}

	mu sync.Mutex
	// The people's own lines, for as long as they have something in them.
	own map[int64]*ownLine
	// How many requests of people are waiting with everyone's or through.
	people int
	// When a person's request last came or went.
	last time.Time
	// yield stops the work nobody waits for that has the turn, or is nil
	// when none has.
	yield func()
}

type ownLine struct {
	turn    chan struct{}
	waiting int
}

// NewLine makes a line that lets one through at a time. It counts as one a
// person has just asked: a server that was restarted may have someone in
// the middle of planning, and the quiet time starts over.
func NewLine() *Line {
	return &Line{turn: make(chan struct{}, 1), own: map[int64]*ownLine{}, last: time.Now()}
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
	l.person(1)
	select {
	case l.turn <- struct{}{}:
		return func() {
			<-l.turn
			l.person(-1)
			leaveOwn()
		}, nil
	case <-ctx.Done():
		l.person(-1)
		leaveOwn()
		return nil, ctx.Err()
	}
}

// person counts a person's request that came (1) or went (-1). One that
// comes has the work nobody waits for give up the turn.
func (l *Line) person(change int) {
	l.mu.Lock()
	l.people += change
	l.last = time.Now()
	yield := l.yield
	l.mu.Unlock()
	if change > 0 && yield != nil {
		yield()
	}
}

// ErrNotQuiet is the error of work nobody waits for when a person has
// asked within the quiet time, or asks while it has the turn.
var ErrNotQuiet = errors.New("a person is asking, or has asked a moment ago")

// Quiet says whether no person has had a request in the line for so long.
func (l *Line) Quiet(quiet time.Duration) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.quiet(quiet)
}

func (l *Line) quiet(quiet time.Duration) bool {
	return l.people == 0 && l.yield == nil && time.Since(l.last) >= quiet
}

// EnterQuiet is Enter for work nobody waits for. It doesn't wait: it takes
// the turn when no person has had a request in the line for the quiet
// time, and fails with ErrNotQuiet otherwise. The context it returns is
// done, with ErrNotQuiet as its cause, as soon as a person's request
// comes: the work is to stop then and give the turn up with leave, and
// the person waits for no longer than that takes.
func (l *Line) EnterQuiet(ctx context.Context, quiet time.Duration) (quietCtx context.Context, leave func(), err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.quiet(quiet) {
		return nil, nil, ErrNotQuiet
	}
	select {
	case l.turn <- struct{}{}:
	default:
		return nil, nil, ErrNotQuiet
	}
	quietCtx, cancel := context.WithCancelCause(ctx)
	l.yield = func() { cancel(ErrNotQuiet) }
	return quietCtx, sync.OnceFunc(func() {
		l.mu.Lock()
		l.yield = nil
		l.mu.Unlock()
		cancel(nil)
		<-l.turn
	}), nil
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
