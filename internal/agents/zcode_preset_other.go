//go:build !darwin && !windows

package agents

import "github.com/monkeyWie/goswarm/internal/config"

func zcodePreset() config.Agent { return zcodeCLI() }
