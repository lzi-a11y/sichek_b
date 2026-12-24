package component

import (
	"context"
	"strings"

	"github.com/scitix/sichek/cmd/command/spec"
	"github.com/scitix/sichek/components/ascend"
	"github.com/scitix/sichek/components/common"
	"github.com/scitix/sichek/consts"
	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
)

func NewAscendCmd() *cobra.Command {
	return newAscendCmd("ascend", "Perform Ascend NPU HealthCheck", ascend.NewComponent)
}
func newAscendCmd(use, short string, factory func(string, string, []string) (common.Component, error)) *cobra.Command {
	var cfgFile, specFile, ignored string
	var verbose bool
	cmd := &cobra.Command{Use: use, Short: short, Run: func(_ *cobra.Command, _ []string) {
		ctx, cancel := context.WithTimeout(context.Background(), consts.CmdTimeout)
		defer cancel()
		if !verbose {
			logrus.SetLevel(logrus.ErrorLevel)
		}
		cfg, _ := spec.EnsureCfgFile(cfgFile)
		sp, _ := spec.EnsureSpecFile(specFile)
		var list []string
		if ignored != "" {
			list = strings.Split(ignored, ",")
		}
		comp, err := factory(cfg, sp, list)
		if err != nil {
			logrus.Error(err)
			return
		}
		res, err := RunComponentCheck(ctx, comp, consts.CmdTimeout)
		if err == nil {
			PrintCheckResults(true, res)
		}
	}}
	cmd.Flags().StringVarP(&cfgFile, "cfg", "c", "", "Path to user config")
	cmd.Flags().StringVarP(&specFile, "spec", "s", "", "Path to hardware spec")
	cmd.Flags().StringVarP(&ignored, "ignored-checkers", "i", "", "Ignored checkers")
	cmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "Enable verbose output")
	return cmd
}
