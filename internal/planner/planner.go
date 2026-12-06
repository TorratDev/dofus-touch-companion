package planner

import (
	"dofus-touch-companion/internal/data"
	"dofus-touch-companion/internal/store"
)

// TaskStatus combines a static MilestoneTask with its persisted completion flag.
type TaskStatus struct {
	data.MilestoneTask
	Completed bool `json:"completed"`
}

// PlanView represents the active progression milestone and next target for a character.
type PlanView struct {
	ProfileID       int64        `json:"profile_id"`
	ProfileName     string       `json:"profile_name"`
	Level           int          `json:"level"`
	MilestoneID     string       `json:"milestone_id"`
	MilestoneTitle  string       `json:"milestone_title"`
	MinLevel        int          `json:"min_level"`
	MaxLevel        int          `json:"max_level"`
	LevelsToNext    int          `json:"levels_to_next"`
	GearHints       []string     `json:"gear_hints"`
	Tasks           []TaskStatus `json:"tasks"`
	CompletedCount  int          `json:"completed_count"`
	TotalCount      int          `json:"total_count"`
}

// Service manages progression milestones and task checklists.
type Service struct {
	store *store.Store
}

func NewService(s *store.Store) *Service {
	return &Service{store: s}
}

// BuildPlan matches the character's level to the current milestone and merges persisted task checks.
func (s *Service) BuildPlan(p store.Profile, gd *data.GameData) (PlanView, error) {
	if gd == nil || len(gd.Milestones) == 0 {
		return PlanView{ProfileID: p.ID, ProfileName: p.Name, Level: p.Level, Tasks: []TaskStatus{}}, nil
	}

	selected := gd.Milestones[len(gd.Milestones)-1]
	for _, m := range gd.Milestones {
		if p.Level >= m.MinLevel && p.Level <= m.MaxLevel {
			selected = m
			break
		}
	}

	checks, err := s.store.ListMilestoneChecks(p.ID)
	if err != nil {
		return PlanView{}, err
	}
	doneMap := make(map[string]bool)
	for _, c := range checks {
		if c.MilestoneID == selected.ID && c.Completed {
			doneMap[c.TaskID] = true
		}
	}

	tasks := make([]TaskStatus, 0, len(selected.Tasks))
	doneCount := 0
	for _, t := range selected.Tasks {
		done := doneMap[t.ID]
		if done {
			doneCount++
		}
		tasks = append(tasks, TaskStatus{
			MilestoneTask: t,
			Completed:     done,
		})
	}

	levelsToNext := max(0, selected.MaxLevel-p.Level)
	return PlanView{
		ProfileID:      p.ID,
		ProfileName:    p.Name,
		Level:          p.Level,
		MilestoneID:    selected.ID,
		MilestoneTitle: selected.Title,
		MinLevel:       selected.MinLevel,
		MaxLevel:       selected.MaxLevel,
		LevelsToNext:   levelsToNext,
		GearHints:      selected.GearHints,
		Tasks:          tasks,
		CompletedCount: doneCount,
		TotalCount:     len(tasks),
	}, nil
}

// ToggleTask updates the completion status of a milestone task for a profile.
func (s *Service) ToggleTask(profileID int64, milestoneID, taskID string, completed bool) error {
	return s.store.SetMilestoneCheck(profileID, milestoneID, taskID, completed)
}
