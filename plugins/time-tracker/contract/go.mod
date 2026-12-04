// Contract tests for Time Tracker. A separate module so the plugin itself
// depends on nothing but the SDK.
module github.com/bertbeck/slate_dev/plugins/time-tracker/contract

go 1.22

require (
	github.com/bertbeck/slate_dev/plugins/time-tracker v0.1.0
	github.com/bertbeck/slate_dev/sandbox/contract-tests v0.1.0
	github.com/bertbeck/slate_dev/sdk/go/slate-sdk v0.1.0
)

require github.com/bertbeck/slate_dev/sandbox/mock-core v0.1.0 // indirect

replace (
	github.com/bertbeck/slate_dev/plugins/time-tracker => ../
	github.com/bertbeck/slate_dev/sandbox/contract-tests => ../../../sandbox/contract-tests
	github.com/bertbeck/slate_dev/sandbox/mock-core => ../../../sandbox/mock-core
	github.com/bertbeck/slate_dev/sdk/go/slate-sdk => ../../../sdk/go/slate-sdk
)
