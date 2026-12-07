package board

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/profile"
	"github.com/ditrytus/acs/internal/version"
)

// withVersion sets [version.Version] to v for the duration of a test, and
// restores it afterward: a test here must not leak a fake version into a
// test that runs after it in the same process.
func withVersion(t *testing.T, v string) {
	t.Helper()
	prev := version.Version
	version.Version = v
	t.Cleanup(func() { version.Version = prev })
}

// withBuild sets [version.Build] to b for the duration of a test, and
// restores it afterward, the same way [withVersion] does for
// [version.Version].
func withBuild(t *testing.T, b string) {
	t.Helper()
	prev := version.Build
	version.Build = b
	t.Cleanup(func() { version.Build = prev })
}

// legacyProjectNoAdoptionRecord makes a project whose own project.created
// event predates this feature: no Version field at all, the shape a
// project made before ACS-113 has. It seeds the log with that one event
// before calling [Init], which then finds a non-empty log and skips
// writing its own project.created — [eventlog.Log.Create] does not
// truncate a log file that already has content.
func legacyProjectNoAdoptionRecord(t *testing.T) *Project {
	t.Helper()
	dir := t.TempDir()
	path := stalePromptFixture(t, dir)
	abs, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()

	log := eventlog.Open(filepath.Join(root, LogFile))
	if err := log.Create(); err != nil {
		t.Fatal(err)
	}
	e, err := eventlog.New(TypeProjectCreated, "", ProjectCreated{Name: "legacy", Profile: "legacy"})
	if err != nil {
		t.Fatal(err)
	}
	e.Actor = human.Name
	if _, err := log.Transact(func([]eventlog.Event) ([]eventlog.Event, error) {
		return []eventlog.Event{e}, nil
	}); err != nil {
		t.Fatal(err)
	}

	p, err := Init(root, Config{Name: "legacy", Prefix: "T", Profile: abs, Checkpoint: CheckpointOff, Fixture: true}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// TestInitRecordsTheRunningVersion proves acceptance criterion 1: a fresh
// project's own project.created event carries the running binary's own
// version, and [State.AdoptedVersion] reads it back as the version this
// project adopted.
func TestInitRecordsTheRunningVersion(t *testing.T) {
	// Not parallel: it changes version.Version or version.Build.
	withVersion(t, "v1.2.3")
	p, _ := stalePromptProject(t)

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if got := unwrap(s.AdoptedVersion()); got != "v1.2.3" {
		t.Errorf("AdoptedVersion() = %q, want %q", got, "v1.2.3")
	}
}

// TestAdoptRecordsAProjectAdoptedEvent proves acceptance criterion 2: `acs
// adopt VERSION` records a project.adopted event with no task subject, and
// a later [State.AdoptedVersion] reads it, not the project.created event's
// own version anymore.
func TestAdoptRecordsAProjectAdoptedEvent(t *testing.T) {
	// Not parallel: it changes version.Version or version.Build.
	withVersion(t, "v1.0.0")
	p, _ := stalePromptProject(t)

	got, err := p.Adopt(human, "v2.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if got != "v2.0.0" {
		t.Errorf("Adopt returned %q, want %q", got, "v2.0.0")
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if adopted := unwrap(s.AdoptedVersion()); adopted != "v2.0.0" {
		t.Errorf("AdoptedVersion() = %q, want %q", adopted, "v2.0.0")
	}

	var last eventlog.Event
	for _, e := range s.events {
		if e.ShortType() == TypeProjectAdopted {
			last = e
		}
	}
	if last.Type == "" {
		t.Fatal("Adopt recorded no project.adopted event")
	}
	if last.Subject != "" {
		t.Errorf("project.adopted subject = %q, want empty (a project fact)", last.Subject)
	}
	if last.Actor != human.Name {
		t.Errorf("project.adopted actor = %q, want %q", last.Actor, human.Name)
	}
}

// TestAdoptDefaultsToTheRunningVersion proves that `acs adopt` with no
// VERSION argument adopts the running binary's own [version.Version].
func TestAdoptDefaultsToTheRunningVersion(t *testing.T) {
	// Not parallel: it changes version.Version or version.Build.
	withVersion(t, "v3.3.3")
	p, _ := stalePromptProject(t)

	got, err := p.Adopt(human, "")
	if err != nil {
		t.Fatal(err)
	}
	if got != "v3.3.3" {
		t.Errorf(`Adopt("") = %q, want the running version %q`, got, "v3.3.3")
	}
}

// TestCheckVersionNoNoticeWhenAdoptedMatchesRunning proves that a project
// whose adopted version already matches the running binary's own gets no
// notice.
func TestCheckVersionNoNoticeWhenAdoptedMatchesRunning(t *testing.T) {
	// Not parallel: it changes version.Version or version.Build.
	withVersion(t, "v1.0.0")
	p, _ := stalePromptProject(t)
	res := spawnInProgress(t, p)

	notice := p.CheckVersion(envFromPlan(res.Plan))
	if notice.Stale || notice.Message != "" {
		t.Errorf("CheckVersion = %+v, want nothing: the project already adopted the running version", notice)
	}
}

// TestCheckVersionNoNoticeWithNoAdoptionRecord proves acceptance criterion
// 4: a project from before this feature — its project.created event
// carries no Version at all — gets no notice, whatever the running
// version is, until its first `acs adopt`.
func TestCheckVersionNoNoticeWithNoAdoptionRecord(t *testing.T) {
	// Not parallel: it changes version.Version or version.Build.
	withVersion(t, "v9.9.9")
	p := legacyProjectNoAdoptionRecord(t)

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if adopted := unwrap(s.AdoptedVersion()); adopted != "" {
		t.Fatalf("AdoptedVersion() = %q, want empty for a legacy project", adopted)
	}

	getenv := func(key string) string {
		if key == "ACS_AGENT" {
			return "developer"
		}
		return ""
	}
	if notice := p.CheckVersion(getenv); notice.Stale || notice.Message != "" {
		t.Errorf("CheckVersion = %+v, want nothing: no adoption record at all", notice)
	}
}

// TestCheckVersionNoticeOncePerSession proves acceptance criterion 3: the
// first CheckVersion of a stale session prints the notice; a second one
// for the same session prints nothing more, although it is still stale.
func TestCheckVersionNoticeOncePerSession(t *testing.T) {
	// Not parallel: it changes version.Version or version.Build.
	withVersion(t, "v2.0.0")
	p, _ := stalePromptProject(t)
	res := spawnInProgress(t, p)
	if _, err := p.Adopt(human, "v1.0.0"); err != nil {
		t.Fatal(err)
	}
	getenv := envFromPlan(res.Plan)

	first := p.CheckVersion(getenv)
	if !first.Stale || first.Message == "" {
		t.Fatalf("first CheckVersion = %+v, want a message", first)
	}
	if !strings.Contains(first.Message, "acs is v2.0.0") || !strings.Contains(first.Message, "adopted v1.0.0") {
		t.Errorf("message = %q, want it to name both versions", first.Message)
	}

	second := p.CheckVersion(getenv)
	if !second.Stale || second.Message != "" {
		t.Errorf("second CheckVersion = %+v, want Stale with no Message: already told once", second)
	}
}

// TestCheckVersionNoNoticeForAHumanShell proves that a caller with no
// ACS_AGENT — a human's own shell, never a spawned session — gets no
// notice this way at all.
func TestCheckVersionNoNoticeForAHumanShell(t *testing.T) {
	// Not parallel: it changes version.Version or version.Build.
	withVersion(t, "v2.0.0")
	p, _ := stalePromptProject(t)
	spawnInProgress(t, p)
	if _, err := p.Adopt(human, "v1.0.0"); err != nil {
		t.Fatal(err)
	}

	notice := p.CheckVersion(func(string) string { return "" })
	if notice.Stale || notice.Message != "" {
		t.Errorf("CheckVersion with no ACS_AGENT = %+v, want nothing", notice)
	}
}

// TestAdoptedVersionKeepsReportingTheDrift proves acceptance criterion 5's
// own foundation: unlike [Project.CheckVersion]'s one-shot notice,
// [State.AdoptedVersion] keeps reporting the same drift every time it is
// asked — the fact `acs check` warns on, every run.
func TestAdoptedVersionKeepsReportingTheDrift(t *testing.T) {
	// Not parallel: it changes version.Version or version.Build.
	withVersion(t, "v2.0.0")
	p, _ := stalePromptProject(t)
	if _, err := p.Adopt(human, "v1.0.0"); err != nil {
		t.Fatal(err)
	}

	for i := range 3 {
		s, err := p.State()
		if err != nil {
			t.Fatal(err)
		}
		if adopted := unwrap(s.AdoptedVersion()); adopted != "v1.0.0" {
			t.Errorf("round %d: AdoptedVersion() = %q, want %q every time", i, adopted, "v1.0.0")
		}
	}
}

// adoptRestrictedToDeveloperProfileYAML is [stalePromptProfileYAML] with a
// project.adopt.restrict list of developer and human, for the restrict
// tests below.
var adoptRestrictedToDeveloperProfileYAML = strings.Replace(
	stalePromptProfileYAML,
	"profile: stale-prompt-test",
	"profile: stale-prompt-test\nproject: {adopt: {restrict: [developer, human]}}",
	1)

// adoptRestrictedProject makes a project like [stalePromptProject], but
// whose profile also restricts `acs adopt` to developer and human.
func adoptRestrictedProject(t *testing.T) *Project {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "profile.yaml")
	writeText(t, path, adoptRestrictedToDeveloperProfileYAML)
	writeText(t, filepath.Join(dir, "agents", "developer.md"), "developer prose\n")
	writeText(t, filepath.Join(dir, "notes", "in-progress", "developer.md"), "note v1\n")
	return newProject(t, path)
}

// TestAdoptByANonHumanActorRefusesUnderTheDefaultList proves that a
// profile naming no project.adopt.restrict list restricts `acs adopt` to
// a human alone: any other actor gets a refusal, and the event is not
// written.
func TestAdoptByANonHumanActorRefusesUnderTheDefaultList(t *testing.T) {
	// Not parallel: it changes version.Version or version.Build.
	withVersion(t, "v1.0.0")
	p, _ := stalePromptProject(t)
	before, err := p.State()
	if err != nil {
		t.Fatal(err)
	}

	_, err = p.Adopt(developer, "v2.0.0")
	if err == nil || !strings.Contains(err.Error(), "only human adopts") {
		t.Fatalf("developer adopt = %v, want a refusal naming human", err)
	}

	after, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if len(after.events) != len(before.events) {
		t.Errorf("event count = %d, want %d: the refused adopt must write nothing", len(after.events), len(before.events))
	}
	if got := unwrap(after.AdoptedVersion()); got != "v1.0.0" {
		t.Errorf("AdoptedVersion() = %q, want %q unchanged", got, "v1.0.0")
	}
}

// TestAdoptByAListedActorWritesTheEvent proves that a profile's own
// project.adopt.restrict list admits an agent type it names: the
// project.adopted event carries that actor, with no override.
func TestAdoptByAListedActorWritesTheEvent(t *testing.T) {
	// Not parallel: it changes version.Version or version.Build.
	withVersion(t, "v1.0.0")
	p := adoptRestrictedProject(t)

	if _, err := p.Adopt(developer, "v2.0.0"); err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if got := unwrap(s.AdoptedVersion()); got != "v2.0.0" {
		t.Errorf("AdoptedVersion() = %q, want %q", got, "v2.0.0")
	}
	var last eventlog.Event
	for _, e := range s.events {
		if e.ShortType() == TypeProjectAdopted {
			last = e
		}
	}
	if last.Actor != developer.Name {
		t.Errorf("project.adopted actor = %q, want %q", last.Actor, developer.Name)
	}
	var d ProjectAdopted
	if err := last.DecodeData(&d); err != nil || d.Override {
		t.Errorf("a listed actor's adopt must not record an override: %+v, %v", d, err)
	}
}

// TestAdoptByAnActorNotOnTheListRefusesAndWritesNothing proves that a
// declared project.adopt.restrict list still refuses an actor it does not
// name, and writes no event.
func TestAdoptByAnActorNotOnTheListRefusesAndWritesNothing(t *testing.T) {
	// Not parallel: it changes version.Version or version.Build.
	withVersion(t, "v1.0.0")
	p := adoptRestrictedProject(t)
	before, err := p.State()
	if err != nil {
		t.Fatal(err)
	}

	_, err = p.Adopt(coordinator, "v2.0.0")
	if err == nil || !strings.Contains(err.Error(), "only developer or human adopts") {
		t.Fatalf("coordinator adopt = %v, want a refusal naming developer or human", err)
	}

	after, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if len(after.events) != len(before.events) {
		t.Errorf("event count = %d, want %d: the refused adopt must write nothing", len(after.events), len(before.events))
	}
}

// TestAdoptByHumanOutsideTheListRecordsAnOverride proves that a human
// still gets through a project.adopt.restrict list that does not name
// human, the same as an unlisted human can still do a restricted
// transition, and that the event records it as an override.
func TestAdoptByHumanOutsideTheListRecordsAnOverride(t *testing.T) {
	// Not parallel: it changes version.Version or version.Build.
	withVersion(t, "v1.0.0")
	dir := t.TempDir()
	path := filepath.Join(dir, "profile.yaml")
	src := strings.Replace(stalePromptProfileYAML, "profile: stale-prompt-test",
		"profile: stale-prompt-test\nproject: {adopt: {restrict: [developer]}}", 1)
	writeText(t, path, src)
	writeText(t, filepath.Join(dir, "agents", "developer.md"), "developer prose\n")
	writeText(t, filepath.Join(dir, "notes", "in-progress", "developer.md"), "note v1\n")
	p := newProject(t, path)

	if _, err := p.Adopt(human, "v2.0.0"); err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	var last eventlog.Event
	for _, e := range s.events {
		if e.ShortType() == TypeProjectAdopted {
			last = e
		}
	}
	var d ProjectAdopted
	if err := last.DecodeData(&d); err != nil || !d.Override {
		t.Errorf("the override is not recorded: %+v, %v", d, err)
	}
}

// TestVersionNoticeNamesTheOldChangelogForAnOlderAdoption proves that the
// notice names docs/CHANGELOG.md only for an adoption before the entry files.
func TestVersionNoticeNamesTheOldChangelogForAnOlderAdoption(t *testing.T) {
	t.Parallel()
	restrict := profile.Actors{"human"}
	before := versionNoticeMessage("v2", "v1", changelogFolderStart.Add(-time.Second), restrict)
	if !strings.Contains(before, "docs/changelog/ and docs/CHANGELOG.md since v1") {
		t.Errorf("notice before the entry files = %q, want both changelogs", before)
	}
	after := versionNoticeMessage("v2", "v1", changelogFolderStart, restrict)
	if strings.Contains(after, "CHANGELOG.md") || !strings.Contains(after, "docs/changelog/ since v1") {
		t.Errorf("notice after the entry files = %q, want only the folder", after)
	}
}
