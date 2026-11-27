package web

import "embed"

//go:embed index.html js/*.js
var Files embed.FS
