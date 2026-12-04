module github.com/bertbeck/slate_dev/sandbox/staging

go 1.22

require (
	github.com/bertbeck/slate_dev/plugins/time-tracker v0.1.0
	github.com/bertbeck/slate_dev/sandbox/mock-core v0.1.0
	github.com/bertbeck/slate_dev/sdk/go/slate-sdk v0.1.0
)

replace (
	github.com/bertbeck/slate_dev/plugins/time-tracker => ../../plugins/time-tracker
	github.com/bertbeck/slate_dev/sandbox/mock-core => ../mock-core
	github.com/bertbeck/slate_dev/sdk/go/slate-sdk => ../../sdk/go/slate-sdk
)
