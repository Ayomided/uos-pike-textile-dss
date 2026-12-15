package service

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"sync"
	"time"

	"adediiji.uk/uos-pike-textile-dss/internal/catalogue"
	"adediiji.uk/uos-pike-textile-dss/internal/optimiser"
	"adediiji.uk/uos-pike-textile-dss/internal/rules"
	"adediiji.uk/uos-pike-textile-dss/internal/store"
	"adediiji.uk/uos-pike-textile-dss/internal/user"
)

type Env struct {
	Set *rules.Set
	Cal *catalogue.Calendar
}

type Planner interface {
	Solve(ctx context.Context, req optimiser.Request) (*optimiser.Response, error)
}

type Service struct {
	// Optimiser is optional. When it fails the service falls back and says so.
	Optimiser Planner
	Store     *store.Store
	Colours   *catalogue.ColourCatalogue
	Now       func() time.Time
	Log       *slog.Logger

	mu   sync.Mutex
	envs map[string]*Env
	// past          []history.Job
	// pastSynthetic bool
}

func New(st *store.Store, cat *catalogue.ColourCatalogue, now func() time.Time, log *slog.Logger) *Service {
	if now == nil {
		now = time.Now
	}
	if log == nil {
		log = slog.Default()
	}
	return &Service{Store: st, Colours: cat, Now: now, Log: log, envs: map[string]*Env{}}
}

func (s *Service) Today() time.Time { return catalogue.Day(s.Now()) }

func (s *Service) Seed(ctx context.Context, fsys fs.FS, dir string, users []user.User) error {
	if err := s.Store.SeedUsers(ctx, users); err != nil {
		return err
	}
	n, err := s.Store.CountRuleSets(ctx)
	if err != nil || n > 0 {
		return err
	}
	set, err := rules.Load(fsys, dir)
	if err != nil {
		return err
	}
	if issues := rules.Validate(set); rules.HasErrors(issues) {
		return fmt.Errorf("service: shipped rule set is invalid: %v", issues)
	}
	files, err := rules.Marshal(set)
	if err != nil {
		return err
	}
	now := s.Now()
	if err := s.Store.SaveRuleSet(ctx, set.Version(), set.Costing.EffectiveFrom.String(), "system", store.RulePublished, files, now); err != nil {
		return err
	}
	return nil
	// return s.Store.AddAudit(ctx, now, "system", "ruleset.seed", set.Version(), "imported the shipped rule set on first start")
}

func (s *Service) Env(ctx context.Context, version string) (*Env, error) {
	s.mu.Lock()
	e, ok := s.envs[version]
	s.mu.Unlock()
	if ok {
		return e, nil
	}
	files, status, err := s.Store.RuleSetFiles(ctx, version)
	if err != nil {
		return nil, err
	}
	e, err = buildEnv(files)
	if err != nil {
		return nil, err
	}
	if status != string(store.RuleDraft) {
		s.mu.Lock()
		s.envs[version] = e
		s.mu.Unlock()
	}
	return e, nil
}

func buildEnv(files rules.Files) (*Env, error) {
	set, err := rules.Parse(files)
	if err != nil {
		return nil, err
	}
	cal, err := catalogue.NewCalendar(set.Calendar)
	if err != nil {
		return nil, err
	}
	return &Env{Set: set, Cal: cal}, nil
}

func (s *Service) ActiveEnv(ctx context.Context) (*Env, error) {
	v, err := s.Store.ActiveVersion(ctx, s.Today())
	if err != nil {
		return nil, fmt.Errorf("service: no published rule set in force: %w", err)
	}
	return s.Env(ctx, v)
}
