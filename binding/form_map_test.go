// Copyright 2019 Gin Core Team. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package binding

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFormBindBracketMapField(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("config[c1]=1&config[c2]=2&configExtra[x]=9&app=3"))
	req.Header.Set("Content-Type", MIMEPOSTForm)

	var got struct {
		Config map[string]string `form:"config"`
		App    int               `form:"app"`
	}
	err := Form.Bind(req, &got)

	require.NoError(t, err)
	require.Equal(t, map[string]string{"c1": "1", "c2": "2"}, got.Config)
	require.Equal(t, 3, got.App)
}
