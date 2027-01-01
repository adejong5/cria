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
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"sync/atomic"
	"time"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/cria"
	"code.vikunja.io/api/pkg/cria/background"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/migration"
	"code.vikunja.io/api/pkg/models"

	"github.com/ThreeDotsLabs/watermill/message"
	"src.techknowlogick.com/xormigrate"
	"xorm.io/builder"
	"xorm.io/xorm"
)

// Kind is the kind of the queue's jobs that estimate a task: a job is
// about a task, by its id (see pkg/cria/background). It is kept in the
// database: don't change it.
const Kind = "duration"

// keyEnabled turns the estimates on, see docs/cria/config.md. They are off
// unless it is set: they tell the model of every person's tasks, also of
// people who never ask it anything. Someone who wants none for the tasks
// they make says so for themselves, see Unwanted.
const keyEnabled = config.Key("cria.ai.estimates.enabled")

// Enabled says whether tasks are estimated: the server is set to, and the
// queue of work nobody waits for is worked.
func Enabled() bool { return keyEnabled.GetBool() && background.Enabled() }

// fillAtOnce is how many tasks one transaction queues.
const fillAtOnce = 500

// Saved is the estimate the model made of a task, kept so that the task
// is asked about once. Only open tasks get one. A task without a row
// hasn't been asked about yet.
type Saved struct {
	TaskID int64 `xorm:"bigint not null pk"`
	// Minutes is one of Lengths, or 0 without a length.
	Minutes int `xorm:"int not null default 0"`
	// None is true for something that needs no length: a thing to buy.
	// Without it and without minutes, the model couldn't tell.
	None bool `xorm:"bool not null default false 'no_length'"`
	// Asked tells the words the estimate was made from, see askedOf: a
	// task whose words are still those isn't asked about again.
	Asked string `xorm:"varchar(64) not null default ''"`

	Created time.Time `xorm:"created not null"`
	Updated time.Time `xorm:"updated not null"`
}

// TableName is the table's name.
func (*Saved) TableName() string { return "cria_task_estimates" }

func init() {
	migration.AddPluginMigrations([]*xormigrate.Migration{{
		ID:          "20270101120000",
		Description: "Create cria_task_estimates",
		Migrate: func(tx *xorm.Engine) error {
			return tx.Sync2(&Saved{}) //nolint:forbidigo // brand-new table
		},
	}})

	db.AddCriaTable(&Saved{})

	background.Register(Kind, estimate)

	for _, name := range []string{
		(&models.TaskCreatedEvent{}).Name(),
		(&models.TaskUpdatedEvent{}).Name(),
		// A task in the trash gets no estimate, and neither do the tasks
		// of a list in the trash: they are asked about when they are back.
		(&models.TaskRestoredEvent{}).Name(),
		(&models.ProjectRestoredEvent{}).Name(),
	} {
		events.RegisterListener(name, &Listener{On: name})
	}

	models.AddCriaTaskHooks(models.CriaTaskHooks{
		Duplicated: duplicate,
		Purged:     purge,
	})

	models.AddCriaCron("* * * * *", Fill)
}

// Get is the estimate of a task, and whether there is one to go by: see
// Many for the tasks that have none. Permissions are the caller's to check.
func Get(s *xorm.Session, taskID int64) (Estimate, bool, error) {
	found, err := Many(s, []int64{taskID})
	if err != nil || len(found) == 0 {
		return Estimate{}, false, err
	}
	return Estimate{Minutes: found[0].Minutes, None: found[0].None}, true, nil
}

// askedOf tells a task's own words, as the model is told them, in a few
// characters: its title and its notes. An estimate is of those. The
// task's list and labels are told to the model as well, but a task that
// only moves or gets a label isn't asked about again.
func askedOf(title, description string) string {
	tells := told(title, description)
	sum := sha256.Sum256([]byte(tells.Title + "\x00" + tells.Notes))
	return hex.EncodeToString(sum[:])
}

// told is a task's own words as the model is told them.
func told(title, description string) Task {
	return cut(Task{Title: title, Notes: cria.PlainText(description)})
}

// Listener puts a task in the queue when it is created, when its words
// change and when it comes back from the trash, and a list's tasks when
// the list comes back. It runs on upstream's event queue, so that no save waits for it.
type Listener struct {
	// The name of the event it listens to.
	On string
}

// Name defines the name for the listener
func (l *Listener) Name() string { return "cria.duration." + l.On }

// Handle is executed when a task was created, changed or restored, or a
// project restored.
func (l *Listener) Handle(msg *message.Message) error {
	if !Enabled() {
		return nil
	}
	var event struct {
		Project *struct {
			ID int64 `json:"id"`
		} `json:"project"`
		Task *struct {
			ID          int64  `json:"id"`
			Title       string `json:"title"`
			Description string `json:"description"`
			Done        bool   `json:"done"`
			CreatedBy   *struct {
				ID int64 `json:"id"`
			} `json:"created_by"`
		} `json:"task"`
	}
	if err := json.Unmarshal(msg.Payload, &event); err != nil {
		return err
	}
	if l.On == (&models.ProjectRestoredEvent{}).Name() {
		if event.Project == nil || event.Project.ID == 0 {
			return nil
		}
		return queueOpen(builder.Eq{"tasks.project_id": event.Project.ID})
	}
	task := event.Task
	// A task that is done needs no length any more: it gets one when it
	// is opened again, which is a change too.
	if task == nil || task.ID == 0 || task.Done {
		return nil
	}
	maker := int64(0)
	if task.CreatedBy != nil {
		maker = task.CreatedBy.ID
	}
	// Read first, with that session closed before one is opened to write.
	needs, err := needsJob(task.ID, maker, askedOf(task.Title, task.Description))
	if err != nil || !needs {
		return err
	}
	return cria.InWriteSession(func(s *xorm.Session) error {
		return background.Add(s, Kind, task.ID)
	})
}

// needsJob says whether a task that changed is to be asked about. Most
// changes of a task are not of its words: those only read. So does the
// task of someone who wants no estimates, where the event says who made
// it (maker, or 0): the job looks again, at the task itself.
func needsJob(taskID, maker int64, asked string) (bool, error) {
	s := db.NewReadSession()
	defer s.Close()
	if maker != 0 {
		if wanted, err := Wanted(s, maker); err != nil || !wanted {
			return false, err
		}
	}
	same, err := s.Where("task_id = ? AND asked = ?", taskID, asked).Exist(&Saved{})
	return !same, err
}

// estimate is the queue's handler: it asks the model about one task and
// saves what it says. A task that is gone, in the trash or done is left
// alone, and so is one made by someone who wants no estimates, and one
// whose words the saved estimate is of.
func estimate(ctx context.Context, taskID int64) error {
	// Turned off since the job was added: the model is told nothing.
	if !Enabled() {
		return nil
	}
	task, asked, same, err := read(taskID)
	if err != nil {
		return err
	}
	if same {
		// The estimate is as new as the task again: Fill, which goes by
		// when each last changed, leaves the task alone from here on.
		return cria.InWriteSession(func(s *xorm.Session) error {
			_, err := s.Where("task_id = ?", taskID).Cols("updated").Update(&Saved{})
			return err
		})
	}
	if task == nil {
		return nil
	}
	// No session is held while the model is asked.
	said, err := guess(ctx, 0, *task, true)
	if err != nil {
		return err
	}
	maker := int64(0)
	err = cria.InWriteSession(func(s *xorm.Session) error {
		// A task that went in the meantime gets no row: nothing would
		// remove it.
		// Neither does the task of someone who said meanwhile that they
		// want none.
		made := &models.Task{}
		there, err := s.Where("id = ?", taskID).Cols("id", "created_by_id").Get(made)
		if err != nil || !there {
			return err
		}
		if wanted, err := Wanted(s, made.CreatedByID); err != nil || !wanted {
			return err
		}
		maker = made.CreatedByID
		saved := &Saved{TaskID: taskID, Minutes: said.Minutes, None: said.None, Asked: asked}
		has, err := s.Where("task_id = ?", taskID).Exist(&Saved{})
		if err != nil {
			return err
		}
		if has {
			_, err = s.Where("task_id = ?", taskID).Cols("minutes", "no_length", "asked").Update(saved)
			return err
		}
		_, err = s.Insert(saved)
		return err
	})
	if err != nil || maker == 0 {
		return err
	}
	// Someone who said they want none while this was being saved has
	// deleted their estimates without seeing this one, and this didn't
	// see that they said so. Now that both are done it shows: the
	// estimate goes.
	// Almost never: that is only read.
	r := db.NewReadSession()
	wanted, err := Wanted(r, maker)
	r.Close()
	if err != nil || wanted {
		return err
	}
	return cria.InWriteSession(func(s *xorm.Session) error {
		_, err := s.Where("task_id = ?", taskID).Delete(&Saved{})
		return err
	})
}

// read is what the model is told of a task, with what tells its words
// (askedOf). The task is nil where there is nothing to ask, and same says
// that this is because the saved estimate is of the task's words.
func read(taskID int64) (tells *Task, asked string, same bool, err error) {
	s := db.NewReadSession()
	defer s.Close()

	// The trash's tasks are not found: the model's deleted tag.
	task := &models.Task{}
	has, err := s.Where("id = ?", taskID).Cols("id", "title", "description", "done", "project_id", "created_by_id").Get(task)
	if err != nil || !has || task.Done {
		return nil, "", false, err
	}
	// Whoever made the task may want none of their tasks told to the model.
	wanted, err := Wanted(s, task.CreatedByID)
	if err != nil || !wanted {
		return nil, "", false, err
	}
	// A list in the trash is not found either, and its tasks are not
	// asked about: the trash keeps a list's tasks as they are.
	list := &models.Project{}
	has, err = s.Where("id = ?", task.ProjectID).Cols("id", "title").Get(list)
	if err != nil || !has {
		return nil, "", false, err
	}
	asked = askedOf(task.Title, task.Description)
	same, err = s.Where("task_id = ? AND asked = ?", taskID, asked).Exist(&Saved{})
	if err != nil || same {
		return nil, "", same, err
	}
	// As it is stored: guess cuts it to size.
	tells = &Task{Title: task.Title, Notes: cria.PlainText(task.Description), List: list.Title}
	err = s.Table("labels").
		Join("INNER", "label_tasks", "label_tasks.label_id = labels.id").
		Where("label_tasks.task_id = ?", taskID).
		Asc("labels.id").Limit(maxLabels).
		Cols("labels.title").Find(&tells.Labels)
	if err != nil {
		return nil, "", false, err
	}
	return tells, asked, false, nil
}

// duplicate gives the copies of tasks the estimates of the tasks they are
// copies of: their words are the same.
func duplicate(s *xorm.Session, newTaskIDs map[int64]int64) error {
	oldIDs := make([]int64, 0, len(newTaskIDs))
	for oldID := range newTaskIDs {
		oldIDs = append(oldIDs, oldID)
	}
	// A few hundred at a time: a list that is copied can have more tasks
	// than a database takes values in one statement.
	for part := range slices.Chunk(oldIDs, fillAtOnce) {
		var estimates []*Saved
		if err := s.Where(builder.In("task_id", part)).Find(&estimates); err != nil {
			return err
		}
		if len(estimates) == 0 {
			continue
		}
		// Not for someone who wants none: a copy is its maker's task.
		newIDs := make([]int64, 0, len(estimates))
		for _, each := range estimates {
			newIDs = append(newIDs, newTaskIDs[each.TaskID])
		}
		var theirs []int64
		err := s.Table("tasks").Where(builder.In("id", newIDs)).And(builder.NotIn("created_by_id", unwanted())).Cols("id").Find(&theirs)
		if err != nil {
			return err
		}
		wanted := make(map[int64]struct{}, len(theirs))
		for _, id := range theirs {
			wanted[id] = struct{}{}
		}
		copies := make([]*Saved, 0, len(theirs))
		for _, each := range estimates {
			id := newTaskIDs[each.TaskID]
			if _, has := wanted[id]; has {
				copies = append(copies, &Saved{TaskID: id, Minutes: each.Minutes, None: each.None, Asked: each.Asked})
			}
		}
		if len(copies) == 0 {
			continue
		}
		if _, err := s.Insert(&copies); err != nil {
			return err
		}
	}
	return nil
}

// purge removes what is kept for a task that is deleted for good.
func purge(s *xorm.Session, taskID int64) error {
	if _, err := s.Where("task_id = ?", taskID).Delete(&Saved{}); err != nil {
		return err
	}
	return background.Remove(s, Kind, taskID)
}

var filled atomic.Bool

// Fill puts every open task without an estimate in the queue, once after
// the server has started, and every one that changed after its estimate
// was made: the tasks that were there before the server estimated any,
// those of a time it had no model or wasn't set to estimate, and those
// whose job was given up. From then on the Listener keeps up.
func Fill() {
	if !Enabled() || !filled.CompareAndSwap(false, true) {
		return
	}
	if err := queueOpen(nil); err != nil {
		// The next minute's run tries again.
		filled.Store(false)
		log.Errorf("[Cria duration] Queueing the tasks without an estimate: %s", err)
	}
}

// queueOpen puts open tasks without an estimate in the queue, and those
// that changed after theirs was made: the tasks the condition is true of,
// or all of them with nil. Whether a task's words changed is the job's to
// tell. The trash's tasks and lists are left out, and the tasks made by
// people who want no estimates. A few hundred tasks at a time, each lot
// in a transaction of its own: a server can have very many.
func queueOpen(of builder.Cond) error {
	for last := int64(0); ; {
		var ids []int64
		err := cria.InWriteSession(func(s *xorm.Session) error {
			tasks := s.Table("tasks").
				Join("INNER", "projects", "projects.id = tasks.project_id").
				Join("LEFT", "cria_task_estimates", "cria_task_estimates.task_id = tasks.id").
				Where("tasks.id > ? AND tasks.done = ?", last, false).
				And(builder.IsNull{"tasks.deleted_at"}).
				And(builder.IsNull{"projects.deleted_at"}).
				// Two stored times are compared by the database, which is
				// safe here: xorm wrote both, the same way. They are to the
				// second, and a change in the second of the estimate is
				// missed: the Listener has queued that one.
				And("cria_task_estimates.task_id IS NULL OR tasks.updated > cria_task_estimates.updated")
			tasks = tasks.And(builder.NotIn("tasks.created_by_id", unwanted()))
			if of != nil {
				tasks = tasks.And(of)
			}
			if err := tasks.Asc("tasks.id").Limit(fillAtOnce).Cols("tasks.id").Find(&ids); err != nil {
				return err
			}
			return background.Add(s, Kind, ids...)
		})
		if err != nil {
			return err
		}
		if len(ids) < fillAtOnce {
			return nil
		}
		last = ids[len(ids)-1]
	}
}
