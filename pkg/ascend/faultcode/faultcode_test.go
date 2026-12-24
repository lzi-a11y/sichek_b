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
package faultcode

import (
	"testing"

	"github.com/scitix/sichek/consts"
	"github.com/stretchr/testify/require"
)

func TestKnownAndUnknownFaultCodeLevels(t *testing.T) {
	got, ok := Lookup(0x40F84E00, nil)
	require.True(t, ok)
	require.NotEmpty(t, got.Level)
	unknown, ok := Lookup(0xABCDEF, nil)
	require.False(t, ok)
	require.Equal(t, consts.LevelCritical, unknown.Level)
}

func TestFaultCodeOverrideAndWideHex(t *testing.T) {
	overrides := map[string]string{"0x200001002": consts.LevelWarning}
	got, ok := Lookup(0x200001002, overrides)
	require.True(t, ok)
	require.Equal(t, consts.LevelWarning, got.Level)
	separate, _ := Lookup(0x020001002, nil)
	wide, _ := Lookup(0x200001002, nil)
	require.NotEqual(t, separate.Code, wide.Code)
}
