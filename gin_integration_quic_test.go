// Copyright 2017 Manu Martinez-Almeida. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build !noquic

package gin

import (
	"crypto/tls"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/quic-go/quic-go/http3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunQUIC(t *testing.T) {
	router := New()
	router.GET("/example", func(c *Context) { c.String(http.StatusOK, "it worked") })

	go func() {
		assert.NoError(
			t,
			router.RunQUIC(
				":8443",
				"./testdata/certificate/cert.pem",
				"./testdata/certificate/key.pem",
			),
		)
	}()

	transport := &http3.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
	defer func() {
		require.NoError(t, transport.Close())
	}()
	client := &http.Client{Transport: transport, Timeout: time.Second}
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		resp, err := client.Get("https://localhost:8443/example")
		if !assert.NoError(c, err) {
			return
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		assert.NoError(c, err)
		assert.Equal(c, http.StatusOK, resp.StatusCode)
		assert.Equal(c, "it worked", string(body))
	}, 5*time.Second, 10*time.Millisecond)

	require.Error(
		t,
		router.RunQUIC(
			":8443",
			"./testdata/certificate/cert.pem",
			"./testdata/certificate/key.pem",
		),
	)
}
