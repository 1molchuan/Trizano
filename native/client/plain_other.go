//go:build !js

package client

import "net/http"

// Plain sends requests that carry nothing of this device, to pages of the web.
var Plain Doer = http.DefaultClient
