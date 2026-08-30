// Package tasks implements Smart CP automation: the recurring jobs that
// generate invoices, suspend overdue services, sync domains and keep the
// platform's data fresh. It is the counterpart of the WHMCS cron.
package tasks

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/robfig/cron/v3"

	"github.com/smartcp/smartcp/internal/models"
	"github.com/smartcp/smartcp/internal/services"
)

// Task is one automation job.
type Task struct {
	Name        string
	Title       string
	Schedule    string // cron expression
	Description string
	Run         func(ctx context.Context) (Result, error)
}

// Result summarises what a task did.
type Result struct {
	Processed int      `json:"processed"`
	Message   string   `json:"message"`
	Warnings  []string `json:"warnings,omitempty"`
}

// Scheduler owns the task registry and the cron runtime.
type Scheduler struct {
	svc   *services.Container
	log   *slog.Logger
	cron  *cron.Cron
	mu    sync.RWMutex
	tasks map[string]Task
	order []string
}

// New builds the scheduler with every bundled task registered.
func New(svc *services.Container) *Scheduler {
	location, err := time.LoadLocation(svc.Cfg.Cron.Timezone)
	if err != nil {
		location = time.UTC
	}

	s := &Scheduler{
		svc:   svc,
		log:   svc.Log.With(slog.String("component", "cron")),
		cron:  cron.New(cron.WithLocation(location), cron.WithSeconds()),
		tasks: map[string]Task{},
	}
	s.registerDefaults()
	return s
}

// Register adds a task to the registry.
func (s *Scheduler) Register(t Task) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.tasks[t.Name]; exists {
		panic("tasks: duplicate task " + t.Name)
	}
	s.tasks[t.Name] = t
	s.order = append(s.order, t.Name)
}

// Tasks lists the registered tasks in registration order.
func (s *Scheduler) Tasks() []Task {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Task, 0, len(s.order))
	for _, name := range s.order {
		out = append(out, s.tasks[name])
	}
	return out
}

// Start schedules every task and begins running them.
func (s *Scheduler) Start() error {
	for _, task := range s.Tasks() {
		t := task
		if _, err := s.cron.AddFunc(t.Schedule, func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
			defer cancel()
			if _, err := s.RunTask(ctx, t.Name); err != nil {
				s.log.Error("görev başarısız", slog.String("task", t.Name),
					slog.String("error", err.Error()))
			}
		}); err != nil {
			return fmt.Errorf("tasks: %s zamanlanamadı: %w", t.Name, err)
		}
	}
	s.cron.Start()
	s.log.Info("otomasyon başlatıldı", slog.Int("tasks", len(s.Tasks())))
	return nil
}

// Stop halts the scheduler, waiting for running jobs to finish.
func (s *Scheduler) Stop() {
	ctx := s.cron.Stop()
	select {
	case <-ctx.Done():
	case <-time.After(30 * time.Second):
		s.log.Warn("çalışan görevler zamanında bitmedi")
	}
}

// RunTask executes one task by name and records the run.
func (s *Scheduler) RunTask(ctx context.Context, name string) (*Result, error) {
	s.mu.RLock()
	task, ok := s.tasks[name]
	s.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("tasks: bilinmeyen görev: %s", name)
	}

	started := time.Now()
	run := models.CronTaskRun{Task: name, StartedAt: started}
	if err := s.svc.DB.WithContext(ctx).Create(&run).Error; err != nil {
		s.log.Warn("görev kaydı oluşturulamadı", slog.String("error", err.Error()))
	}

	s.log.Info("görev başlıyor", slog.String("task", name))
	result, err := task.Run(ctx)

	finished := time.Now()
	run.FinishedAt = &finished
	run.DurationMS = finished.Sub(started).Milliseconds()
	run.Success = err == nil
	run.Processed = result.Processed
	run.Output = result.Message
	if err != nil {
		run.Error = err.Error()
	}
	if run.ID > 0 {
		s.svc.DB.WithContext(ctx).Save(&run)
	}

	if err != nil {
		return &result, err
	}
	s.log.Info("görev tamamlandı",
		slog.String("task", name),
		slog.Int("processed", result.Processed),
		slog.Duration("took", finished.Sub(started).Round(time.Millisecond)))
	return &result, nil
}

// RunAll executes every task in order, collecting the results. It is what the
// external cron entry point calls.
func (s *Scheduler) RunAll(ctx context.Context) map[string]any {
	out := map[string]any{}
	for _, task := range s.Tasks() {
		result, err := s.RunTask(ctx, task.Name)
		entry := map[string]any{"processed": 0}
		if result != nil {
			entry["processed"] = result.Processed
			entry["message"] = result.Message
		}
		if err != nil {
			entry["error"] = err.Error()
		}
		out[task.Name] = entry
	}
	return out
}

// History returns the most recent runs of every task.
func (s *Scheduler) History(ctx context.Context, limit int) ([]models.CronTaskRun, error) {
	var runs []models.CronTaskRun
	err := s.svc.DB.WithContext(ctx).Order("started_at desc").Limit(limit).Find(&runs).Error
	return runs, err
}

// Status pairs each registered task with its last run.
func (s *Scheduler) Status(ctx context.Context) []map[string]any {
	runs, _ := s.History(ctx, 200)
	latest := map[string]models.CronTaskRun{}
	for _, run := range runs {
		if _, seen := latest[run.Task]; !seen {
			latest[run.Task] = run
		}
	}

	out := make([]map[string]any, 0, len(s.Tasks()))
	for _, task := range s.Tasks() {
		entry := map[string]any{
			"name": task.Name, "title": task.Title,
			"schedule": task.Schedule, "description": task.Description,
		}
		if run, ok := latest[task.Name]; ok {
			entry["last_run"] = run
		}
		out = append(out, entry)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i]["title"].(string) < out[j]["title"].(string)
	})
	return out
}
