// Copyright 2026 Gin Core Team. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build noquic

package gin

import (
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunQUICDisabled(t *testing.T) {
	router := New()
	err := router.RunQUIC(
		":8443",
		"./testdata/certificate/cert.pem",
		"./testdata/certificate/key.pem",
	)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "noquic")
}

func TestNoQUICDependencies(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-tags", "noquic", ".").CombinedOutput()
	require.NoError(t, err, string(out))
	assert.NotContains(t, string(out), "github.com/quic-go/")
}
