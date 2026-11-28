package web

import "embed"

//go:embed index.html admin.html js/*.js assets/*.js css/*.css
var Files embed.FS
