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

	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"

	"xorm.io/xorm"
)

const (
	// maxLists and maxLabels are how many of each the model is given to pick from.
	maxLists  = 200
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
// (see check), so who its tasks can be given to is not asked.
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
	var first, named []*models.Project
	for _, project := range projects {
		// A saved filter has an id below zero, and takes no tasks.
		if project.ID <= 0 || project.IsArchived || project.MaxPermission == nil || *project.MaxPermission < models.PermissionWrite {
			continue
		}
		title := strings.TrimSpace(project.Title)
		known.Lists = append(known.Lists, List{ID: project.ID, Title: title})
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
	asked := slices.Concat(first, named)

	labels, _, _, err := models.GetLabelsForUser(s, u, nil, 1, maxLabels)
	if err != nil {
		return nil, fmt.Errorf("the labels of user %d: %w", u.ID, err)
	}
	seen := map[int64]bool{}
	var others []PreviewLabel
	for _, label := range labels {
		if seen[label.ID] {
			continue
		}
		seen[label.ID] = true
		each := PreviewLabel{ID: label.ID, Title: strings.TrimSpace(label.Title)}
		// The person's own label of a name before someone else's.
		if label.CreatedByID == u.ID {
			known.Labels = append(known.Labels, each)
		} else {
			others = append(others, each)
		}
	}
	known.Labels = append(known.Labels, others...)

	people := map[int64]bool{}
	for i, project := range asked {
		if i == maxListsAsked {
			break
		}
		users, err := models.ListUsersFromProject(s, project, u, "")
		if err != nil {
			return nil, fmt.Errorf("the people of list %d: %w", project.ID, err)
		}
		of := make(map[int64]bool, len(users))
		for _, each := range users {
			of[each.ID] = true
			if !people[each.ID] && len(known.People) < maxPeople {
				people[each.ID] = true
				known.People = append(known.People, PreviewPerson{ID: each.ID, Username: each.Username, Name: strings.TrimSpace(each.Name)})
			}
		}
		known.PeopleOf[project.ID] = of
	}
	return known, nil
}
