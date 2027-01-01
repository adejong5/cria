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

package duration

import (
	"slices"
	"time"

	"code.vikunja.io/api/pkg/cria"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/migration"
	"code.vikunja.io/api/pkg/models"

	"src.techknowlogick.com/xormigrate"
	"xorm.io/builder"
	"xorm.io/xorm"
)

// Unwanted is a person who wants no estimates: the tasks they made are not
// told to the model for one, and have none. Someone without a row wants
// them, on a server that makes any.
type Unwanted struct {
	UserID  int64     `xorm:"bigint not null pk"`
	Created time.Time `xorm:"created not null"`
}

// TableName is the table's name.
func (*Unwanted) TableName() string { return "cria_estimates_unwanted" }

func init() {
	migration.AddPluginMigrations([]*xormigrate.Migration{{
		ID:          "20270101180000",
		Description: "Create cria_estimates_unwanted",
		Migrate: func(tx *xorm.Engine) error {
			return tx.Sync2(&Unwanted{}) //nolint:forbidigo // brand-new table
		},
	}})

	db.AddCriaTable(&Unwanted{})

	models.AddCriaUserDeleted(func(s *xorm.Session, userID int64) error {
		_, err := s.Where("user_id = ?", userID).Delete(&Unwanted{})
		return err
	})
}

// unwanted are the people who want no estimates, for a query of tasks.
func unwanted() *builder.Builder {
	return builder.Select("user_id").From((&Unwanted{}).TableName())
}

// Wanted says whether a person wants the tasks they make estimated. It
// says nothing of whether the server makes estimates: see Enabled.
func Wanted(s *xorm.Session, userID int64) (bool, error) {
	no, err := s.Where("user_id = ?", userID).Exist(&Unwanted{})
	return !no, err
}

// SetWanted saves whether a person wants the tasks they make estimated.
// Someone who wants none loses the estimates of their tasks at once;
// someone who wants them again gets them as the model has time.
func SetWanted(userID int64, wanted bool) error {
	changed := false
	err := cria.InWriteSession(func(s *xorm.Session) error {
		was, err := Wanted(s, userID)
		if err != nil || was == wanted {
			return err
		}
		changed = true
		if wanted {
			_, err = s.Where("user_id = ?", userID).Delete(&Unwanted{})
			return err
		}
		if _, err := s.Insert(&Unwanted{UserID: userID}); err != nil {
			return err
		}
		// The jobs about their tasks stay in the queue, and ask nothing
		// when their turn comes.
		theirs := builder.Select("id").From("tasks").Where(builder.Eq{"created_by_id": userID})
		_, err = s.Where(builder.In("task_id", theirs)).Delete(&Saved{})
		return err
	})
	if err != nil && !wanted {
		// Said twice at once, the second finds the first's row in its way:
		// then it is said, and the first has deleted the estimates.
		s := db.NewReadSession()
		now, again := Wanted(s, userID)
		s.Close()
		if again == nil && !now {
			return nil
		}
	}
	// Only someone who wanted none until now has tasks to catch up on:
	// said again, it looks through no tasks.
	if err != nil || !changed || !wanted || !Enabled() {
		return err
	}
	// What they said is saved: tasks that couldn't be queued are not
	// their error to be told of. Those are queued when the server next
	// starts, or when they change.
	if err := queueOpen(builder.Eq{"tasks.created_by_id": userID}); err != nil {
		log.Errorf("[Cria duration] Queueing the tasks of user %d, who wants estimates again: %s", userID, err)
	}
	return nil
}

// OfTask is a task's estimate, as the API gives it out.
type OfTask struct {
	TaskID  int64 `json:"task_id" readOnly:"true" doc:"The task the estimate is of."`
	Minutes int   `json:"minutes" readOnly:"true" doc:"How long the task takes, as the language model guessed from its words: 15, 30, 45, 60, 90, 120, 180 or 240 minutes. 0: no length, either because the task needs none (no_length) or because the model couldn't tell."`
	None    bool  `json:"no_length" readOnly:"true" doc:"True for a task that needs no length: a thing to buy."`
}

// Many are the estimates of tasks, in the order asked. A task without an
// estimate is left out, and so is one that is done, whose estimate is of
// no use any more, and one made by someone who wants none: an estimate
// that was saved at the moment they said so is not given out.
// Permissions are the caller's to check.
func Many(s *xorm.Session, taskIDs []int64) ([]*OfTask, error) {
	byTask := make(map[int64]*Saved, len(taskIDs))
	for part := range slices.Chunk(taskIDs, fillAtOnce) {
		var saved []*Saved
		err := s.Table(&Saved{}).
			Join("INNER", "tasks", "tasks.id = cria_task_estimates.task_id").
			Where(builder.In("cria_task_estimates.task_id", part)).
			And("tasks.done = ?", false).
			And(builder.IsNull{"tasks.deleted_at"}).
			And(builder.NotIn("tasks.created_by_id", unwanted())).
			Cols("cria_task_estimates.task_id", "cria_task_estimates.minutes", "cria_task_estimates.no_length").
			Find(&saved)
		if err != nil {
			return nil, err
		}
		for _, each := range saved {
			byTask[each.TaskID] = each
		}
	}
	estimates := make([]*OfTask, 0, len(byTask))
	for _, id := range taskIDs {
		if each, has := byTask[id]; has {
			estimates = append(estimates, &OfTask{TaskID: id, Minutes: each.Minutes, None: each.None})
			delete(byTask, id)
		}
	}
	return estimates, nil
}
