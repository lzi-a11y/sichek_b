/*
Copyright 2024 The Scitix Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/
package component

import (
	"context"
	"strings"
	"time"

	"github.com/scitix/sichek/components/ascend"
	"github.com/scitix/sichek/components/common"
	"github.com/scitix/sichek/consts"
	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
)

func NewAscendCmd() *cobra.Command {
	return newAscendCmd("ascend", "Perform Ascend NPU HealthCheck", consts.CmdTimeout, ascend.NewComponent)
}
func newAscendCmd(use, short string, timeout time.Duration, factory func(string, string, []string) (common.Component, error)) *cobra.Command {
	var cfgFile, specFile, ignored string
	var verbose bool
	cmd := &cobra.Command{Use: use, Short: short, Run: func(_ *cobra.Command, _ []string) {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		if !verbose {
			logrus.SetLevel(logrus.ErrorLevel)
		}
		cfg, sp := cfgFile, specFile
		var list []string
		if ignored != "" {
			list = strings.Split(ignored, ",")
		}
		comp, err := factory(cfg, sp, list)
		if err != nil {
			logrus.Error(err)
			return
		}
		res, err := RunComponentCheck(ctx, comp, timeout)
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
