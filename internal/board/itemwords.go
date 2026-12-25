package board

import (
	"cmp"
	"strings"

	"github.com/ditrytus/acs/internal/profile"
)

// The type and the outcomes that the translation of the old assumption events
// works on.
const (
	assumptionType     = "assumption"
	outcomeAcknowledge = "acknowledge"
	outcomeReject      = "reject"
)

// typeWords is what the engine says about the type of the old assumptions,
// which a profile cannot say yet.
type typeWords struct {
	// verb is the word for what the opener did.
	verb string
	// busy gives what a button says while the close with an outcome runs.
	busy map[string]string
	// history gives the word of an outcome in the history of `acs show`, where
	// it differs from [Project.ItemState].
	history map[string]string
}

var assumptionWords = typeWords{
	verb:    "assumed",
	busy:    map[string]string{outcomeAcknowledge: "Acknowledging…", outcomeReject: "Rejecting…"},
	history: map[string]string{outcomeAcknowledge: "acked"},
}

// assumptionTypeName is the type of items that takes the old assumptions.
func (p *Project) assumptionTypeName() string {
	return cmp.Or(p.Profile.Legacy[profile.LegacyAssumption], assumptionType)
}

// itemWords returns the words of the type typ, empty for a type that has none.
func (p *Project) itemWords(typ string) typeWords {
	if typ == p.assumptionTypeName() {
		return assumptionWords
	}
	return typeWords{}
}

// HistoryState is [Project.ItemState] as a line of the history of `acs show`
// says it.
func (p *Project) HistoryState(i *Item) string {
	return cmp.Or(p.itemWords(i.Type).history[i.Outcome], p.ItemState(i))
}

func withArticle(noun string) string {
	if noun != "" && strings.ContainsRune("aeiou", rune(noun[0])) {
		return "an " + noun
	}
	return "a " + noun
}
