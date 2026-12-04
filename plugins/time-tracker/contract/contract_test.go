package contract_test

import (
	"testing"

	timetracker "github.com/bertbeck/slate_dev/plugins/time-tracker"
	"github.com/bertbeck/slate_dev/sandbox/contract-tests"
	sdk "github.com/bertbeck/slate_dev/sdk/go/slate-sdk"
)

// TestContract runs the Slate plugin contract suite against Time Tracker.
func TestContract(t *testing.T) {
	contract.Run(t, func() sdk.Plugin { return timetracker.New() }, contract.Options{
		SourceDir:  "..",
		FlutterDir: "../flutter",
	})
}
