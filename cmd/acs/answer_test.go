package main

import (
	"strings"
	"testing"
)

func TestAnswerRefusesAQuestionThatIsNoSequenceNumber(t *testing.T) {
	for _, value := range []string{"0", "-3", "first"} {
		err := runAnswer(t.TempDir(), []string{"T-1", "--question", value, "blue"})
		if err == nil || !strings.Contains(err.Error(), "want the sequence number of the event that asked") {
			t.Errorf("--question %s: err = %v", value, err)
		}
	}
}
