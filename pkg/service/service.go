// Package service is the public composition API used by both self-hosted Goswarm
// and separately maintained commercial services. It contains no account/billing
// policy; callers configure storage and trusted admission hooks.
package service

import (
	"net/http"

	"github.com/monkeyWie/goswarm/internal/deviceservice"
	"github.com/monkeyWie/goswarm/internal/webui"
	"github.com/monkeyWie/qent/punch"
	"gorm.io/gorm"
)

type Server = deviceservice.Server
type Device = deviceservice.Device
type Admission = deviceservice.Admission

func Open(path string, origins []string) (*Server, error) { return deviceservice.New(path, origins) }
func WithDatabase(db *gorm.DB, origins []string) (*Server, error) {
	return deviceservice.NewWithDB(db, origins)
}
func Web() http.Handler { return webui.Handler() }

var ListenSTUN = punch.ListenSTUN
var ListenTCPSTUN = punch.ListenTCPSTUN
