package component

import (
	"github.com/scitix/sichek/components/common"
	"github.com/scitix/sichek/components/ubnet"
	"github.com/scitix/sichek/consts"
	"github.com/spf13/cobra"
)

func NewUbnetCmd() *cobra.Command {
	return newAscendCmd("ubnet", "Perform Ascend UB network HealthCheck", consts.UbnetCmdTimeout, func(cfg, spec string, ignored []string) (common.Component, error) {
		return ubnet.NewComponent(cfg, spec, ignored)
	})
}
