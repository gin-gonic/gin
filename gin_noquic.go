// Copyright 2026 Gin Core Team. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build noquic

package gin

import "errors"

// RunQUIC is disabled when Gin is built with the noquic build tag.
// It always returns an error without starting a server.
func (engine *Engine) RunQUIC(addr, certFile, keyFile string) error {
	return errors.New("gin: RunQUIC is disabled when built with the noquic build tag")
}
