package studio

import (
	"testing"

	"github.com/kaiser-chris/pdx-parser-go/game"
)

// TestGradingOf checks that every game is graded, and that a game not told
// apart is graded as Victoria 3, as every folder was before the games were
// told apart.
func TestGradingOf(t *testing.T) {
	cases := []struct {
		of          game.Game
		graded      game.Game
		environment string
	}{
		{game.Unknown, game.Victoria3, "environment_standard"},
		{game.Victoria3, game.Victoria3, "environment_standard"},
		{game.EuropaUniversalis5, game.EuropaUniversalis5, "portrait_editor"},
		{game.CrusaderKings3, game.CrusaderKings3, "environment_head"},
	}

	for _, test := range cases {
		grading := GradingOf(test.of)

		if grading.Game != test.graded || grading.DefaultEnvironment != test.environment || grading.Grade == nil {
			t.Errorf("GradingOf(%v) = %v starting in %q, want %v starting in %q",
				test.of, grading.Game, grading.DefaultEnvironment, test.graded, test.environment)
		}
	}
}
