package main

import (
	"testing"

	"go.opencensus.io/stats/view"
	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	view.Stop() // the Gemini SDK imports opencensus, which starts a worker when it loads
	goleak.VerifyTestMain(m)
}
