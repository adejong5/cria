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
package sentence

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"

	"xorm.io/xorm"
)

// maxLists is how many lists the model is given to pick from. A person
// with more has the rest left out: the list a task goes to by default is
// fetched by itself then, and a list past that can't be named.
var maxLists = 200

const (
	// maxLabels is how many labels the model is given to pick from.
	maxLabels = 200
	// maxPeople is how many people the model is given to pick from, and
	// maxListsAsked how many lists are asked whom their tasks can be given
	// to: asking one takes several queries.
	maxPeople     = 60
	maxListsAsked = 6
)

// Gather collects what a person has to pick from for a sentence, as that
// person: the lists they can add tasks to, the labels they can use, and
// whom a task can be given to. That is asked of the lists the task can
// end up in: the one it goes to by default, first, and the ones the
// sentence names. A list the sentence doesn't name is never the task's
// (see check), so who its tasks can be given to is not asked. Where the
// sentence names more lists than are asked about, the one the task ends
// up in is asked about afterwards (Known.Later).
func Gather(s *xorm.Session, u *user.User, defaultList int64, text string) (*Known, error) {
	known := &Known{PeopleOf: map[int64]map[int64]bool{}, Self: u.Username}

	found, _, _, err := (&models.Project{Expand: models.ProjectExpandableRights}).ReadAll(s, u, "", 1, maxLists)
	if err != nil {
		return nil, fmt.Errorf("the lists of user %d: %w", u.ID, err)
	}
	projects, ok := found.([]*models.Project)
	if !ok {
		return nil, fmt.Errorf("projects.ReadAll returned unexpected type %T", found)
	}
	writable := map[int64]*models.Project{}
	var first, named []*models.Project
	for _, project := range projects {
		// A saved filter has an id below zero, and takes no tasks.
		if project.ID <= 0 || project.IsArchived || project.MaxPermission == nil || *project.MaxPermission < models.PermissionWrite {
			continue
		}
		title := strings.TrimSpace(project.Title)
		known.Lists = append(known.Lists, List{ID: project.ID, Title: title})
		writable[project.ID] = project
		switch {
		case project.ID == defaultList:
			first = append(first, project)
		case says(text, title):
			named = append(named, project)
		}
	}
	// A short name ("A", "Home") is in many sentences that don't mean it.
	// Where more lists are named than are asked about, the longer names
	// go first: they are the ones a sentence has on purpose.
	slices.SortStableFunc(named, func(a, b *models.Project) int {
		return cmp.Compare(utf8.RuneCountInString(strings.TrimSpace(b.Title)), utf8.RuneCountInString(strings.TrimSpace(a.Title)))
	})
	// The list the task goes to by default, when the person has more lists than were read.
	if len(first) == 0 && defaultList > 0 && len(projects) >= maxLists {
		own, err := defaultOf(s, u, defaultList)
		if err != nil {
			return nil, err
		}
		if own != nil {
			known.Lists = append(known.Lists, List{ID: own.ID, Title: strings.TrimSpace(own.Title)})
			writable[own.ID] = own
			first = append(first, own)
		}
	}
	asked := slices.Concat(first, named)

	if known.Labels, err = labelsOf(s, u); err != nil {
		return nil, err
	}

	people := map[int64]bool{}
	for i, project := range asked {
		if i == maxListsAsked {
			break
		}
		users, of, err := peopleOf(s, u, project)
		if err != nil {
			return nil, err
		}
		for _, each := range users {
			if !people[each.ID] && len(known.People) < maxPeople {
				people[each.ID] = true
				known.People = append(known.People, PreviewPerson{ID: each.ID, Username: each.Username, Name: strings.TrimSpace(each.Name)})
			}
		}
		known.PeopleOf[project.ID] = of
	}
	known.Later = func(list int64) (map[int64]bool, error) { return peopleLater(u, writable[list]) }
	return known, nil
}

// defaultOf reads the list a task goes to by default by itself: nil when
// it isn't there, is archived, or is none the person can add tasks to.
func defaultOf(s *xorm.Session, u *user.User, id int64) (*models.Project, error) {
	own, err := models.GetProjectSimpleByID(s, id)
	if models.IsErrProjectDoesNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("the default list %d: %w", id, err)
	}
	if own.IsArchived {
		return nil, nil
	}
	can, err := own.CanWrite(s, u)
	if err != nil {
		return nil, fmt.Errorf("the default list %d: %w", id, err)
	}
	if !can {
		return nil, nil
	}
	return own, nil
}

// labelsOf are the labels a person can put on a task, each once: their
// own of a name before someone else's.
func labelsOf(s *xorm.Session, u *user.User) ([]PreviewLabel, error) {
	labels, _, _, err := models.GetLabelsForUser(s, u, nil, 1, maxLabels)
	if err != nil {
		return nil, fmt.Errorf("the labels of user %d: %w", u.ID, err)
	}
	seen := map[int64]bool{}
	var own, others []PreviewLabel
	for _, label := range labels {
		if seen[label.ID] {
			continue
		}
		seen[label.ID] = true
		each := PreviewLabel{ID: label.ID, Title: strings.TrimSpace(label.Title)}
		if label.CreatedByID == u.ID {
			own = append(own, each)
		} else {
			others = append(others, each)
		}
	}
	return append(own, others...), nil
}

// peopleLater asks whom a list's tasks can be given to when the model's
// answer is there, and so in a session of its own: the one the rest was
// read in is closed by then. Nil for a list that is none of the person's.
func peopleLater(u *user.User, project *models.Project) (map[int64]bool, error) {
	if project == nil {
		return nil, nil
	}
	s := db.NewReadSession()
	defer s.Close()
	_, of, err := peopleOf(s, u, project)
	return of, err
}

// peopleOf are the people a list's tasks can be given to, and their ids.
func peopleOf(s *xorm.Session, u *user.User, project *models.Project) ([]*user.User, map[int64]bool, error) {
	users, err := models.ListUsersFromProject(s, project, u, "")
	if err != nil {
		return nil, nil, fmt.Errorf("the people of list %d: %w", project.ID, err)
	}
	of := make(map[int64]bool, len(users))
	for _, each := range users {
		of[each.ID] = true
	}
	return users, of, nil
}
