package web

import "embed"

//go:embed index.html admin.html js/*.js
var Files embed.FS
