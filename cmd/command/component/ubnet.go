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
