package running

import (
	"sync"
)

// recorder buffers listener events from a parallel worker so they can be
// replayed in order on the shared (non thread-safe) listener.
type recorder struct {
	mu     sync.Mutex
	events []func(Listener)
}

func (r *recorder) add(f func(Listener)) {
	r.mu.Lock()
	r.events = append(r.events, f)
	r.mu.Unlock()
}

func (r *recorder) StartSuite(s *Suite, res *SuiteResult) {
	r.add(func(l Listener) { l.StartSuite(s, res) })
}
func (r *recorder) EndSuite(s *Suite, res *SuiteResult) {
	r.add(func(l Listener) { l.EndSuite(s, res) })
}
func (r *recorder) StartTest(t *Test, res *TestResult) {
	r.add(func(l Listener) { l.StartTest(t, res) })
}
func (r *recorder) EndTest(t *Test, res *TestResult) { r.add(func(l Listener) { l.EndTest(t, res) }) }
func (r *recorder) Message(m Message)                { r.add(func(l Listener) { l.Message(m) }) }

func (r *recorder) replay(l Listener) {
	if l == nil {
		return
	}
	for _, e := range r.events {
		e(l)
	}
}

// parallelEnabled reports whether child suites of s can run concurrently.
func (r *Runner) parallelEnabled(s *Suite) bool {
	return r.opts.Processes > 1 && len(s.Suites) > 1 && len(r.extraListeners) == 0 && !r.opts.ExitOnFailure
}

// runChildrenParallel executes child suites in separate runners. Each worker
// starts from a copy of the current global variables, like separate
// processes started after the parent suite setup.
func (r *Runner) runChildrenParallel(children []*Suite, parent *SuiteResult, failure string) []*SuiteResult {
	results := make([]*SuiteResult, len(children))
	recorders := make([]*recorder, len(children))
	workers := make([]*Runner, len(children))
	sem := make(chan struct{}, r.opts.Processes)
	var wg sync.WaitGroup
	for i, c := range children {
		opts := r.opts
		opts.Processes = 0
		opts.VariableFiles = nil
		opts.Listeners = nil
		rec := &recorder{}
		opts.Listener = rec
		w := NewRunner(opts)
		w.scopes.Global = r.scopes.Global.Copy()
		w.scopes.SeedInherited(r.scopes.Inherited())
		w.prevTest = r.prevTest
		workers[i], recorders[i] = w, rec
		wg.Add(1)
		go func(i int, c *Suite) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[i] = workers[i].runSuite(c, parent, failure, "")
			workers[i].Close()
		}(i, c)
	}
	wg.Wait()
	for i := range children {
		recorders[i].replay(r.opts.Listener)
		r.errors = append(r.errors, workers[i].errors...)
		if workers[i].fatal {
			r.fatal = true
		}
	}
	return results
}
