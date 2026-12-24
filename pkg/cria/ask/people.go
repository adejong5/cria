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

package ask

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"

	"xorm.io/xorm"
)

// person is someone as the model knows them: by what they are called.
// A username is never told to the model, unless it is what someone who
// has given no name is called by.
type person struct {
	username string
	// name is the name they gave themselves: empty for someone who gave none.
	name string
	// called is what the model is told to call them, and no two people are
	// called the same: the first word of their name, or their username
	// where someone else answers to that word too. Never more of a name
	// than one word: a name is its bearer's writing, and several words
	// could be written to be followed.
	called string
}

// spaced is a name with one space between its words and none around them.
func spaced(name string) string { return strings.Join(strings.Fields(name), " ") }

// aUsername is a username the model is told: short, and made of what a
// word is made of. An account can have nearly anything for a username,
// and someone who would go by another kind is not told of, as someone
// past the people who are told is not. Every one of these is a username
// a search takes (plain), so whoever the model is told of it can name.
var aUsername = regexp.MustCompile(`^[\p{L}\p{M}\p{N}._-]{1,40}$`)

// aName is what a name the model is told is made of: letters, digits,
// spaces, and the few signs names have.
var aName = regexp.MustCompile(`^[\p{L}\p{M}\p{N} .'’-]+$`)

// nameOf is the name someone gave themselves as the model is told it,
// and none when it is made of anything a name isn't, or is longer than
// a name is: a name is another person's writing, and goes into every
// question of who has a list with them. Someone without such a name goes
// by their username.
func nameOf(u *user.User) string {
	name := spaced(u.Name)
	if !aName.MatchString(name) || utf8.RuneCountInString(name) > maxName || len(strings.Fields(name)) > maxNameWords {
		return ""
	}
	return name
}

// firstOf is the first word of a name.
func firstOf(name string) string {
	if words := strings.Fields(name); len(words) > 0 {
		return words[0]
	}
	return ""
}

// callEach says what each of some people is called: see person. A word
// that is taken, the username of an account, is what nobody else is
// called: someone could name themselves after another to be taken for
// them. And nobody is called "me", which is who asks (whose).
func callEach(people []person, taken map[string]bool) {
	free := func(word string, of person) bool {
		if strings.EqualFold(word, "me") {
			return false
		}
		return !taken[strings.ToLower(word)] || strings.EqualFold(word, of.username)
	}
	// How many people answer to a word: by their username, or the first word of their name.
	answer := map[string]int{}
	for _, each := range people {
		words := map[string]bool{strings.ToLower(each.username): true}
		if each.name != "" {
			words[strings.ToLower(firstOf(each.name))] = true
		}
		for word := range words {
			answer[word]++
		}
	}
	for i, each := range people {
		people[i].called = each.username
		if first := firstOf(each.name); first != "" && answer[strings.ToLower(first)] == 1 && free(first, each) {
			people[i].called = first
		}
	}
}

// peopleWith are who asks, first, and the people they have a list with:
// everyone the app itself shows them as someone a list is shared with.
// Only lists that can have someone in them who is in no list asked
// already are asked: the ones that are shared themselves, and the ones
// that are someone else's. One that isn't shared itself and is in a group
// the person sees is not: it has the people of that group, which is
// asked, or is passed over for the same reason. So the lists of a shared
// group don't use up what may be asked. Of very many shared lists the
// first maxListsAsked are asked, and of very many people the first
// maxPeople are told: anyone past that can still be named by username.
// The people of a list are in the order of their accounts' ids, so that
// who is told of very many doesn't change from one question to the next.
func peopleWith(s *xorm.Session, u *user.User, lists []*models.Project, with options) (people []person, taken map[string]bool, err error) {
	mostPeople, mostLists := maxPeople, maxListsAsked
	if with.mostPeople > 0 {
		mostPeople = with.mostPeople
	}
	if with.mostLists > 0 {
		mostLists = with.mostLists
	}
	asker, err := user.GetUserByID(s, u.ID)
	if err != nil {
		return nil, nil, fmt.Errorf("user %d: %w", u.ID, err)
	}
	ids := make([]int64, 0, len(lists))
	among := make(map[int64]bool, len(lists))
	for _, list := range lists {
		ids = append(ids, list.ID)
		among[list.ID] = true
	}
	shared, err := models.CriaSharedProjects(s, ids)
	if err != nil {
		return nil, nil, fmt.Errorf("the shared lists of user %d: %w", u.ID, err)
	}
	seen := map[int64]bool{asker.ID: true}
	out := []person{{username: asker.Username, name: nameOf(asker)}}
	asked := 0
	for _, list := range lists {
		inGroup := list.ParentProjectID != nil && among[*list.ParentProjectID]
		if !shared[list.ID] && (list.OwnerID == asker.ID || inGroup) {
			continue
		}
		// No list is asked once there are as many people as are told (who asks is one more).
		if asked == mostLists || len(out) > mostPeople {
			break
		}
		asked++
		// Asked list by list, as the app's own pickers ask: who of a list's
		// teams someone sees is upstream's to say, for each list, and one
		// query of our own over all of them would be a second way to say
		// it. The lists asked are few (maxListsAsked).
		users, err := models.ListUsersFromProject(s, list, asker, "")
		if err != nil {
			return nil, nil, fmt.Errorf("the people of list %d: %w", list.ID, err)
		}
		slices.SortFunc(users, func(a, b *user.User) int { return cmp.Compare(a.ID, b.ID) })
		for _, each := range users {
			// An account whose username is "me" can't be told apart from who
			// asks by anything the model could call it: it is not told of,
			// and its tasks are said to be someone else's (calls).
			if !seen[each.ID] && len(out) <= mostPeople && !strings.EqualFold(each.Username, "me") {
				seen[each.ID] = true
				out = append(out, person{username: each.Username, name: nameOf(each)})
			}
		}
	}
	if taken, err = usernamesIn(s, out); err != nil {
		return nil, nil, err
	}
	callEach(out, taken)
	// Someone who goes by a username that is no plain word is not told of:
	// it would be their writing in every question. With a name to go by
	// they are told of like anyone. Who asks is the first, and stays.
	out = slices.DeleteFunc(out, func(each person) bool {
		return each.username != asker.Username && each.called == each.username && !aUsername.MatchString(each.username)
	})
	return out, taken, nil
}

// usernamesIn are the words of people's names, and the names of one
// word, that are the username of an account, in small letters. A
// username is found as it is written or in small letters, which is how
// one the model names is found too (findtime). That an account has a
// username is nothing the person who asks couldn't learn: the app's own
// search for people finds an account by its exact username.
func usernamesIn(s *xorm.Session, people []person) (map[string]bool, error) {
	var words []string
	for _, each := range people {
		for _, word := range []string{each.name, firstOf(each.name)} {
			if word != "" && plain.MatchString(word) {
				words = append(words, word, strings.ToLower(word))
			}
		}
	}
	taken := map[string]bool{}
	if len(words) == 0 {
		return taken, nil
	}
	found, err := user.GetUsersByUsername(s, words, false)
	if err != nil {
		return nil, fmt.Errorf("the usernames among people's names: %w", err)
	}
	for _, each := range found {
		taken[strings.ToLower(each.Username)] = true
	}
	return taken, nil
}

// whose is the username of who the model named: "me" is who asks, and
// anyone else is found by their username, by what they are called, by
// their name, or by its first word, in that order and capitals aside. A
// word that is nobody's is given back as it is: it can be the username of
// someone the model wasn't told of. So is a word that is an account's
// username and none of these people's: it means that account, whatever
// someone here calls themselves. Two people answering to a word is a
// problem the model is told.
func (h *has) whose(said string) (username, problem string) {
	said = spaced(said)
	if len(h.people) > 0 && strings.EqualFold(said, "me") {
		return h.people[0].username, ""
	}
	// A username first: one of these people's, or else an account's that
	// none of them has, which means that account.
	for _, each := range h.people {
		if strings.EqualFold(each.username, said) {
			return each.username, ""
		}
	}
	if h.taken[strings.ToLower(said)] {
		return said, ""
	}
	for _, by := range []func(person) string{
		func(p person) string { return p.called },
		func(p person) string { return p.name },
		func(p person) string { return firstOf(p.name) },
	} {
		var found []person
		for _, each := range h.people {
			if word := by(each); word != "" && strings.EqualFold(word, said) {
				found = append(found, each)
			}
		}
		if len(found) == 1 {
			return found[0].username, ""
		}
		if len(found) > 1 {
			names := make([]string, 0, len(found))
			for _, each := range found {
				names = append(names, each.called)
			}
			return "", fmt.Sprintf("more than one person is called that: %s. Say which of them", strings.Join(names, ", "))
		}
	}
	return said, ""
}

// calls is what the model is told someone of a username is called: the
// username itself for someone it wasn't told of. Not "me", though, which
// is who asks, and no username that is not a plain word: an account of
// such a username is "someone else".
func (h *has) calls(username string) string {
	for _, each := range h.people {
		if strings.EqualFold(each.username, username) {
			return each.called
		}
	}
	if strings.EqualFold(username, "me") || !aUsername.MatchString(username) {
		return "someone else"
	}
	return username
}
