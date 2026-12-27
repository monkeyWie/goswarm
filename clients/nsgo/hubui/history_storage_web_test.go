//go:build js && wasm

package hubui

import (
	"testing"

	"github.com/monkeyWie/goswarm/clients/nsgo/webapi"
	"github.com/monkeyWie/goswarm/pkg/persistence"
)

func timelineTestDAO(t *testing.T) persistence.HistoryDAO { return &webapi.Store{} }
